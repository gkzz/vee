package report

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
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
	var image ImageReference
	var registry, port, tag, digest *string
	if err := decodeRecord(data, targets{"repository": &image.Repository}, targets{"registry": &registry, "port": &port, "tag": &tag, "digest": &digest}); err != nil {
		return nil, err
	}
	for _, component := range []*string{&image.Repository, registry, port, tag, digest} {
		if component != nil && (*component == "" || strings.ContainsAny(*component, " $\r\n\t")) {
			return nil, errors.New("invalid image component")
		}
	}
	if !fs.ValidPath(image.Repository) || image.Repository == "." || strings.ContainsAny(image.Repository, "@:") {
		return nil, errors.New("invalid repository")
	}
	var ref string
	if registry != nil {
		image.Registry = *registry
		ref = *registry
		if strings.ContainsAny(ref, "/@") || strings.Contains(ref, ":") && !(strings.HasPrefix(ref, "[") && strings.HasSuffix(ref, "]")) {
			return nil, errors.New("invalid registry")
		}
	}
	if port != nil {
		if registry == nil || strings.Trim(*port, "0123456789") != "" {
			return nil, errors.New("invalid port")
		}
		image.Port = *port
		ref += ":" + *port
	}
	if registry != nil {
		ref += "/"
	}
	ref += image.Repository
	if tag != nil {
		if strings.ContainsAny(*tag, "@:/") {
			return nil, errors.New("invalid tag")
		}
		image.Tag = *tag
		ref += ":" + *tag
	}
	if digest != nil {
		algorithm, hash, _ := strings.Cut(*digest, ":")
		if algorithm == "" || hash == "" || strings.ContainsAny(hash, ":@/") {
			return nil, errors.New("invalid digest")
		}
		image.Digest = *digest
		ref += "@" + *digest
	}
	if ref != value {
		return nil, errors.New("image details do not match value")
	}
	return &image, nil
}
