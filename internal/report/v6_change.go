package report

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"regexp"
	"strings"
)

type ImageReference struct{ Registry, Port, Repository, Tag, Digest string }

func (r Report) readV6Change(item raw) (Change, error) {
	var c Change
	var kind string
	var before, after, version, details raw
	err := decodeRecord(item, targets{"manager": &c.Manager, "kind": &kind, "packageFile": &c.PackageFile, "depName": &c.DepName, "before": &before, "after": &after, "changeType": &c.ChangeType, "versionChange": &version}, targets{"details": &details})
	if err != nil {
		return c, err
	}
	name, err := r.owner(c.Manager, kind, c.PackageFile)
	if err != nil {
		return c, err
	}
	c.Check = name
	if string(version) != "null" {
		var v VersionChange
		if json.Unmarshal(version, &v) != nil {
			return c, errors.New("invalid versionChange")
		}
		c.VersionChange = &v
	}
	switch name {
	case lockCheck:
		return c, errors.New("lockfile requires groups")
	case minCheck:
		if c.DepName != "mise" {
			return c, errors.New("invalid minimum depName")
		}
	case taskCheck:
		c.Task = new(string)
		err = decodeRecord(details, targets{"task": c.Task}, nil)
	case workflowCheck:
		err = decodeRecord(details, targets{"jobId": &c.JobID}, nil)
		if c.JobID == "" || !validActionPath(c.DepName) {
			return c, errors.New("invalid workflow details or action path")
		}
	case imageCheck:
		var stage raw
		err = decodeRecord(details, targets{"stage": &stage}, nil)
		if err == nil && string(stage) != "null" {
			if json.Unmarshal(stage, &c.Stage) != nil || c.Stage == "" {
				return c, errors.New("invalid stage")
			}
		}
	}
	if err != nil {
		return c, fmt.Errorf("details: %w", err)
	}
	if details != nil && name != taskCheck && name != workflowCheck && name != imageCheck {
		return c, errors.New("unexpected change details")
	}
	c.Before, c.BeforeImage, err = readSide(name, before)
	if err != nil {
		return c, fmt.Errorf("before: %w", err)
	}
	c.After, c.AfterImage, err = readSide(name, after)
	if err != nil {
		return c, fmt.Errorf("after: %w", err)
	}
	if err := c.validateClassification(); err != nil {
		return c, err
	}
	if (name == workflowCheck || name == imageCheck) && c.VersionChange != nil && *c.VersionChange != VersionUnknown {
		return c, errors.New("expected unknown versionChange")
	}
	if name == imageCheck {
		image := c.AfterImage
		if image == nil {
			image = c.BeforeImage
		}
		if image.Repository != c.DepName {
			return c, errors.New("image depName differs from repository")
		}
		if a, b := c.BeforeImage, c.AfterImage; c.Stage == "" && a != nil && b != nil && (a.Registry != b.Registry || a.Port != b.Port || a.Repository != b.Repository) {
			return c, errors.New("unnamed stage changed image identity")
		}
	}
	return c, nil
}

func validActionPath(name string) bool {
	return strings.Contains(name, "/") && fs.ValidPath(name) && !strings.ContainsAny(name, "@ $\\\r\n\t")
}

func readSide(name string, data raw) (*Declaration, *ImageReference, error) {
	if string(data) == "null" {
		return nil, nil, nil
	}
	var d Declaration
	var details raw
	fields := targets{"value": &d.Value}
	if name == goCheck || name == npmCheck || name == imageCheck {
		fields["details"] = &details
	}
	if err := decodeRecord(data, fields, nil); err != nil {
		return nil, nil, err
	}
	switch name {
	case goCheck, npmCheck:
		if err := decodeRecord(details, targets{"depType": &d.DepType}, nil); err != nil {
			return nil, nil, err
		}
		if name == goCheck && d.DepType != "require" && d.DepType != "indirect" || name == npmCheck && d.DepType != "dependencies" && d.DepType != "devDependencies" {
			return nil, nil, errors.New("invalid depType")
		}
	case imageCheck:
		d.DepType = "base-image"
		image, err := parseImage(details, d.Value)
		return &d, image, err
	case workflowCheck:
		d.DepType = "step"
		if d.Value == "" || strings.ContainsAny(d.Value, "@ \r\n\t") || strings.Contains(d.Value, "${{") {
			return nil, nil, errors.New("invalid literal ref")
		}
	case toolsCheck:
		d.DepType = "tools"
	case minCheck:
		d.DepType = "minimum"
	case taskCheck:
		d.DepType = "taskTools"
	}
	return &d, nil, nil
}

func parseImage(data raw, value string) (*ImageReference, error) {
	parsed, err := parseImageReference(value)
	if err != nil {
		return nil, err
	}
	var recorded ImageReference
	fields := targets{"repository": &recorded.Repository}
	if parsed.Registry != "" {
		fields["registry"] = &recorded.Registry
	}
	if parsed.Port != "" {
		fields["port"] = &recorded.Port
	}
	if parsed.Tag != "" {
		fields["tag"] = &recorded.Tag
	}
	if parsed.Digest != "" {
		fields["digest"] = &recorded.Digest
	}
	if err := decodeRecord(data, fields, nil); err != nil {
		return nil, fmt.Errorf("image details do not match value: %w", err)
	}
	if parsed != recorded {
		return nil, errors.New("image details do not match value")
	}
	return &parsed, nil
}

var (
	imagePathComponent   = regexp.MustCompile(`^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*$`)
	imageTag             = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)
	imageDigestAlgorithm = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*(?:[+._-][A-Za-z][A-Za-z0-9]*)*$`)
	imageDigestEncoded   = regexp.MustCompile(`^[A-Fa-f0-9]+$`)
	imageDomainLabel     = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)
)

// parseImageReference validates a literal without adding a default registry,
// namespace or tag.
func parseImageReference(value string) (ImageReference, error) {
	var image ImageReference
	if value == "scratch" {
		return image, errors.New("scratch is not an external image")
	}
	if value == "" || strings.ContainsAny(value, " $\\\r\n\t") {
		return image, errors.New("invalid image reference")
	}
	name, digest, hasDigest := strings.Cut(value, "@")
	if strings.Contains(digest, "@") {
		return image, errors.New("invalid digest")
	}
	if hasDigest {
		algorithm, encoded, ok := strings.Cut(digest, ":")
		if !ok || !imageDigestAlgorithm.MatchString(algorithm) || !validImageDigest(algorithm, encoded) {
			return image, errors.New("invalid digest")
		}
		image.Digest = digest
	}
	// A colon in the final path component separates a tag, not a registry port.
	if i := strings.LastIndexByte(name, ':'); i > strings.LastIndexByte(name, '/') {
		image.Tag = name[i+1:]
		if !imageTag.MatchString(image.Tag) {
			return image, errors.New("invalid tag")
		}
		name = name[:i]
	}
	first, rest, hasPath := strings.Cut(name, "/")
	if hasPath && isRegistryComponent(first) {
		host, port, hasPort, err := splitRegistry(first)
		if err != nil || !validRegistryHost(host) || hasPort && !validRegistryPort(port) {
			return image, errors.New("invalid registry")
		}
		image.Registry = host
		if hasPort {
			image.Port = port
		}
		name = rest
	}
	if !fs.ValidPath(name) || name == "." {
		return image, errors.New("invalid repository")
	}
	for _, component := range strings.Split(name, "/") {
		if !imagePathComponent.MatchString(component) {
			return image, errors.New("invalid repository")
		}
	}
	image.Repository = name
	return image, nil
}

func isRegistryComponent(value string) bool {
	return value == "localhost" || strings.ContainsAny(value, ".:") || value != strings.ToLower(value)
}

func splitRegistry(value string) (host, port string, hasPort bool, err error) {
	if strings.HasPrefix(value, "[") {
		close := strings.IndexByte(value, ']')
		if close < 0 {
			return "", "", false, errors.New("invalid registry")
		}
		host = "[" + value[1:close] + "]"
		suffix := value[close+1:]
		if suffix == "" {
			return host, "", false, nil
		}
		if !strings.HasPrefix(suffix, ":") {
			return "", "", false, errors.New("invalid registry")
		}
		return host, suffix[1:], true, nil
	}
	if strings.Count(value, ":") > 1 {
		return "", "", false, errors.New("invalid registry")
	}
	host, port, hasPort = strings.Cut(value, ":")
	return host, port, hasPort, nil
}

func validRegistryHost(host string) bool {
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		ip, err := netip.ParseAddr(host[1 : len(host)-1])
		return err == nil && ip.Is6()
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Is4()
	}
	if host == "localhost" {
		return true
	}
	if len(host) == 0 || len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if !imageDomainLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func validImageDigest(algorithm, encoded string) bool {
	if !imageDigestEncoded.MatchString(encoded) {
		return false
	}
	want := map[string]int{"sha256": 64, "sha384": 96, "sha512": 128}[algorithm]
	if want != 0 {
		return len(encoded) == want
	}
	return len(encoded) >= 32
}

func validRegistryPort(port string) bool {
	if port == "" {
		return false
	}
	for _, c := range port {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
