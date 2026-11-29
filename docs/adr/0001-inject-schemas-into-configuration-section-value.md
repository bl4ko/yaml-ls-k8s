# 1. Inject schemas into the configuration section value

## Status

Accepted

## Context

yamlls asks the editor for settings with a `workspace/configuration` request whose items name sections, for example `[{"section": "yaml"}, ...]`. The editor answers with an array that has one element per item, and each element is the value of that section, not an object keyed by the section name. For the `yaml` section the first element is `{"schemas": {...}, "schemaStore": {...}}`, not `{"yaml": {"schemas": {...}}}`.

## Decision

`interceptConfigResponse` in `internal/proxy/editor.go` writes the detected schemas into `results[0]["schemas"]`, merged over any schemas the editor already configured. It never writes to `results[0]["yaml"]["schemas"]`.

## Consequences

Detected schemas reach yamlls without editor configuration changes, and user-configured `yaml.schemas` entries stay in place unless a detected schema has the same key. The proxy depends on `yaml` being the first requested section; a yamlls change to the item order breaks injection.
