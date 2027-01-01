# Orchard guide

**Orchard** deploys your services from one file. This guide takes about *ten minutes*,
and ends with a service that's running. If you've done this before, go to the
[reference](reference.md) or its [commands](reference.md#commands).

> [!TIP]
> Press `]` to go from link to link, and `enter` to follow one.

## Install

You need `Go 1.24` or newer, or one of the [prebuilt packages](https://example.com/orchard/releases).

```sh
go install example.com/orchard@latest
orchard version
```

Then log in with <kbd>ctrl</kbd>+<kbd>l</kbd>, or from a script:

```sh
orchard login --token "$ORCHARD_TOKEN"
```

## First deploy

1. Describe the service in `orchard.toml`.
2. Run `orchard plan`, which says what would change:
   - what's *new*
   - what's ~~gone~~ removed
   - what restarts, and for how long it can't be reached while that goes on
3. Run `orchard apply`.

### The file

```toml
[service.web]
image = "web:1.4.2"
replicas = 3 # one for each zone

[service.web.health]
path = "/healthz"
every = "10s"
```

Each service has a name, an image, and as many replicas as you want.

### The plan

A plan has a line for each change:

| Change | What it does | Restarts |
|:-------|:-------------|---------:|
| `create` | starts a service that isn't there yet | 0 |
| `scale` | starts more replicas or stops some, one after the other | 0 |
| `replace` | starts the new version beside the old one, and then moves the traffic over | 1 |

> [!WARNING]
> A `replace` needs room for both versions at once.

## Roll back

Every deploy can be undone:

```go
func undo(ctx context.Context, c *orchard.Client) error {
	last, err := c.Deploys(ctx, orchard.Limit(2))
	if err != nil {
		return fmt.Errorf("read the deploys: %w", err)
	}
	return c.Apply(ctx, last[1]) // the one before
}
```

> The best rollback is the one you've tried on a quiet day.

## Checklist

- [x] Install it
- [x] Deploy a service
- [ ] Try a rollback
- [ ] Read about [the limits](reference.md#limits)

## Get help

Ask in the [forum](https://example.com/orchard/forum), or write to help@example.com.
