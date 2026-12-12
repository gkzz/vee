"""Offline controls for issue #29. The transport only records requests."""

import unittest

MODULE = "github.com/gogo/protobuf"
PRIVATE = "example.org/private"
TARGETS = [(MODULE, "v1.3.1"), (MODULE, "v1.3.2"), (PRIVATE + "/key", "v1.0.0")]


def probe(send):
    states = ["excluded"] * len(TARGETS)
    findings = [[] for _ in TARGETS]
    pending = {}
    for index, (name, version) in enumerate(TARGETS):
        if name == PRIVATE or name.startswith(PRIVATE + "/"):
            continue
        states[index] = "incomplete"
        pending[index] = {"package": {"ecosystem": "Go", "name": name}, "version": version}

    for _ in range(3):
        if not pending:
            break
        status, body = send({"queries": list(pending.values())})
        if status != 200:
            for index in pending:
                states[index] = f"HTTP {status}"
            break
        results = body.get("results")
        if not isinstance(results, list) or len(results) != len(pending):
            break  # A missing positional slot makes the entire page ambiguous.
        following = {}
        for (index, query), result in zip(pending.items(), results):
            if not isinstance(result, dict):
                continue
            findings[index].extend(item["id"] for item in result.get("vulns", []))
            token = result.get("next_page_token")
            if token:
                following[index] = dict(query, page_token=token)
            else:
                states[index] = "terminal"
        pending = following
    return states, findings


P1 = {"package": {"ecosystem": "Go", "name": MODULE}, "version": "v1.3.1"}
P2 = {"package": {"ecosystem": "Go", "name": MODULE}, "version": "v1.3.2"}
FIRST = {"vulns": [{"id": "A"}], "next_page_token": "next"}
LAST = {"vulns": [{"id": "B"}]}
BOTH = [{"next_page_token": "one"}, {"next_page_token": "two"}]
CONTINUE_BOTH = [dict(P1, page_token="one"), dict(P2, page_token="two")]


class ProbeTests(unittest.TestCase):
    def check_pages(self, exchanges, states, findings):
        requests = []

        def intercept(payload):
            self.assertLess(len(requests), len(exchanges))
            queries, status, results = exchanges[len(requests)]
            self.assertEqual(payload, {"queries": queries})
            requests.append(payload)
            return status, {"results": results}

        actual_states, actual_findings = probe(intercept)
        self.assertEqual(len(requests), len(exchanges))
        self.assertEqual(actual_states, states + ["excluded"])
        self.assertEqual(actual_findings, findings + [[]])

    def test_pages(self):
        self.check_pages([
            ([P1, P2], 200, [FIRST, {}]),
            ([dict(P1, page_token="next")], 200, [LAST]),
        ], ["terminal", "terminal"], [["A", "B"], []])

    def test_second_only(self):
        self.check_pages([
            ([P1, P2], 200, [{}, FIRST]),
            ([dict(P2, page_token="next")], 200, [LAST]),
        ], ["terminal", "terminal"], [[], ["A", "B"]])

    def test_distinct_tokens(self):
        self.check_pages([
            ([P1, P2], 200, BOTH),
            (CONTINUE_BOTH, 200, [LAST, {}]),
        ], ["terminal", "terminal"], [["B"], []])

    def test_second_outlasts_first(self):
        self.check_pages([
            ([P1, P2], 200, BOTH),
            (CONTINUE_BOTH, 200, [LAST, FIRST]),
            ([dict(P2, page_token="next")], 200, [LAST]),
        ], ["terminal", "terminal"], [["B"], ["A", "B"]])

    def test_page_limit(self):
        self.check_pages([
            ([P1, P2], 200, BOTH),
            (CONTINUE_BOTH, 200, [LAST, FIRST]),
            ([dict(P2, page_token="next")], 200, [dict(LAST, next_page_token="more")]),
        ], ["terminal", "incomplete"], [["B"], ["A", "B"]])

    def test_omitted(self):
        self.check_pages([
            ([P1, P2], 200, [{}]),
        ], ["incomplete", "incomplete"], [[], []])

    def check_failure(self, status, expected):
        self.check_pages([
            ([P1, P2], 200, [FIRST, {}]),
            ([dict(P1, page_token="next")], status, []),
        ], [expected, "terminal"], [["A"], []])

    def test_partial(self):
        self.check_failure(200, "incomplete")

    def test_initial_failure(self):
        self.check_pages([
            ([P1, P2], 503, []),
        ], ["HTTP 503", "HTTP 503"], [[], []])

    def test_unavailable(self):
        self.check_failure(503, "HTTP 503")

    def test_rate_limit(self):
        self.check_failure(429, "HTTP 429")


if __name__ == "__main__":
    unittest.main(verbosity=2)
