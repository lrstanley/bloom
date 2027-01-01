# Reference

What each command and setting does. New here? Start with [the guide](guide.md).

## Commands

### orchard plan

Shows what `apply` would change, without changing it.

```sh
orchard plan [--json] [service...]
```

### orchard apply

Makes the changes, one service after the other.

| Flag | What it does | Default |
|:-----|:-------------|:-------:|
| `--yes` | doesn't ask first | off |
| `--timeout` | how long a service can take to get healthy | `5m` |
| `--parallel` | how many services change at once | 1 |

### orchard logs

Follows the logs of a service. See also [roll back](guide.md#roll-back).

## Settings

- `image` is what the service runs.
- `replicas` is how many there are of it.
- `health.path` is what's asked whether it's up:
  - any `2xx` is
  - anything else isn't

## Limits

A project can have 200 services[^1], and each of them 50 replicas.

[^1]: Ask for more if you need them.
