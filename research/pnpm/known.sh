#!/usr/bin/env bash
set -euo pipefail
repo=${1:?Pass REPO as an absolute path}
out=${2:?Pass OUT as a new directory}
mkdir -- "$out"
base=f044e3a48dacce73838e2abc946fd098b759ca02
while read -r pr head; do
  for stage in 3a 3b 4; do
    file="$out/$pr-$stage.txt"
    if [[ $stage == 4 ]]; then file="$out/$pr.json"; fi
    node diff.mjs "$repo" "$base" "$head" "$stage" > "$file"
    node diff.mjs "$repo" "$base" "$head" "$stage" | cmp "$file" -
  done
  jq -e --arg base "$base" --arg head "$head" \
    '.base == $base and .mergeBase == $base and .head == $head' "$file" >/dev/null
  echo "Verified revisions and repeatability for $pr"
done <<'CASES'
100 21d811772407831e4e4f536a4be9ac4eb99a1dfd
101 012ca93a462ddae9c872b36f9f20d56ed89e758f
104 63940c7455ae043362179df977761238dc2c3ea4
CASES

# Check concrete edges independently of aggregate counts.
jq -e '
  def ids: map(.id);
  def changed($from; $to):
    any(.transitive[]; .direction == "downgrade" and
      any(.paths[]; (.before|ids) == $from and (.after|ids) == $to));
  ["textlint@15.8.0","glob@14.0.6"] as $old |
  ["textlint@16.1.4","glob@13.0.7"] as $new |
  (.direct|length)==1 and .direct[0].name=="textlint" and .direct[0].direction=="upgrade" and
  changed($old;$new) and
  changed($old+["minimatch@11.0.10"];$new+["minimatch@10.2.6"]) and
  changed($old+["path-scurry@3.0.0"];$new+["path-scurry@2.0.2"])
' "$out/100.json" >/dev/null
# Hand-traced snapshot edges. Check every path, including unexpected extras.
for pr in 101 104; do
  jq -e --arg pr "$pr" '
    def edge($old; $new): [$old, $new];
    ["textlint@15.8.0","glob@14.0.6"] as $old |
    ["textlint@15.8.0","glob@15.0.3"] as $new |
    ($old+["minimatch@11.0.10"]) as $m1 |
    ($new+["minimatch@11.0.22"]) as $m2 |
    (if $pr=="101" then
       [edge($old; ["textlint@15.8.0","glob@14.0.9"])]
     else
       [edge($old;$new), edge($m1;$m2),
        edge($old+["path-scurry@3.0.0"]; $new+["path-scurry@4.1.5"]),
        edge($m1+["brace-expansion@5.0.13"]; $m2+["brace-expansion@5.1.6"]),
        edge($m1+["@isaacs/nonrecursive-glob-match@1.1.0"]; $m2+["@isaacs/nonrecursive-glob-match@1.1.10"])]
     end) as $expected |
    .direct==[] and .added==[] and .ambiguous==[] and
    (.transitive|length)==($expected|length) and
    all(.transitive[]; .direction=="upgrade" and .pathCount==1) and
    ([.transitive[].paths[] | edge(.before|map(.id); .after|map(.id))]|sort)==($expected|sort) and
    ([.removed[]|map(.id)]|sort)==(if $pr=="101" then [] else
      [$old+["minipass@7.1.3"], $old+["path-scurry@3.0.0","lru-cache@11.5.3"],
       $old+["path-scurry@3.0.0","minipass@7.1.3"]]|sort end)
  ' "$out/$pr.json" >/dev/null
  cmp "$out/$pr-3a.txt" "$out/$pr-3b.txt"
done
echo "Verified known transitions"
