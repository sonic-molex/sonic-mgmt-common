# Entity → namespace mapping (`entity_namespace.json`)

Platform file used by `translib/db` (`GetMDBNameFromEntity`) for multi-DB
namespace selection. **JSON is the only mapping path**: a missing file, or no
matching `names` / `rules` entry, yields `"host"`.

## Install path

| Build tree | Runtime |
|---|---|
| `device/<vendor>/<platform>/entity_namespace.json` in **sonic-buildimage** | `/usr/share/sonic/platform/entity_namespace.json` |

Same delivery mechanism as `asic.conf` (`ASIC_CONFIG_PATH`). Override the
runtime path with env `ENTITY_NAMESPACE_CONFIG_PATH`.

## Miss → host

There is no built-in `componentType-chassisId-slot-number` or compact parser.
Every unresolved case returns `"host"`:

- no file / unreadable / malformed / empty file
- no matching `names` or `rules`
- mapping/rule that yields an unknown namespace
- `slot_group` that does not capture a number
- non-string entities (e.g. numeric `uint16` / `uint32`)

### Behavior changes vs PR14 built-in parsing

| Case | PR14 built-in | This design |
|---|---|---|
| `AMPLIFIER-1-1-1` with no JSON | `asic0` (slot 1) | `"host"` |
| `ATTENUATOR-1-2-1` with no JSON | `asic1` | `"host"` |
| `SLOT-2` with no JSON | `asic1` | `"host"` |
| Numeric entity (`uint16`/`uint32`, `value/100`) | `asic*` | `"host"` (JSON is string-only) |
| Compact `OA0-0` with no JSON | was `asic0` on the old OtnOptical path | `"host"` unless a compact rule is shipped |

Vendors that need asic namespaces must ship rules (or exact `names`) in this file.

## Schema

Primary example: **`AMPLIFIER-1-1-1`** → chassis `1`, slot `1`, number `1` →
namespace **`asic0`**.

```json
{
  "names": {
    "AMPLIFIER-1-1-1": "asic0",
    "ATTENUATOR-1-2-1": "asic1"
  },
  "rules": [
    {
      "match": "^AMPLIFIER-\\d+-(\\d+)-",
      "slot_group": 1,
      "slot_offset": 0
    },
    {
      "match": "^ATTENUATOR-\\d+-(\\d+)-",
      "slot_group": 1,
      "slot_offset": 0
    },
    {
      "match": "^[A-Z]+(\\d+)-",
      "slot_group": 1,
      "slot_offset": 1
    }
  ]
}
```

- **`names`**: exact entity string → namespace. Example:
  `"AMPLIFIER-1-1-1": "asic0"`.
- **`rules`**: ordered regex list. First match wins.
  - **`namespace`**: fixed namespace string, or
  - **`slot_group`** + optional **`slot_offset`**: parse an integer from that
    capture group, compute `slot = group_value + slot_offset`, then
    `DBNameBySlot` (1-based slot → `asic{slot-1}`). For
    `componentType-chassisId-slot-number` names the slot is already 1-based, so
    use `slot_offset: 0`. Example: `AMPLIFIER-1-1-1` matches
    `^AMPLIFIER-\d+-(\d+)-`, capture `1` → slot 1 → `asic0`.

### Optional compact rule

Vendors that still use compact OTN names (`OA0-0`, `VOA0-1`, …) can add:

```json
{ "match": "^[A-Z]+(\\d+)-", "slot_group": 1, "slot_offset": 1 }
```

That maps `OA0-0` → capture `0` → slot `1` → `asic0`. Place it **after** more
specific `AMPLIFIER-…` / `ATTENUATOR-…` rules so those keep winning first.

Resulting namespace must exist in the loaded multi-DB namespace list
(`host`, `asic0`, …); otherwise the result is `"host"`.

## Compatibility with PR15 (OA/VOA transformers)

`oa_name_get_namespace_xfmr` / `attn_name_get_namespace_xfmr` (sonic-otn#15)
should call `db.GetMDBNameFromEntity`. Without a platform JSON file (or without
matching rules), those xfmrs will get `"host"` for every keyed entity. URI key
extraction, `ygRoot` splitting, and `"*"` for list-without-key stay in the
transformers. The commented `customGetNamespaceFunc` stubs can be deleted.

## Sample

See `tools/test/entity_namespace.json`.
