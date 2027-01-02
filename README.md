# Tender

Tender is the device agent of the Orchard suite. It runs on a person's
machine, as that person, and reports what only the machine can see to the
members an estate names. Where the estate asks for it, it also keeps the
machine on its person's tools. A tender is the small boat that carries
things between a ship and the shore.

Each member owns its reader, a small module in the member's own
repository. Tender compiles the readers in and owns what they share: the
identity, the schedule, the saved place, and sending again after a
failure.

This build carries four readers:

| Reader | Member | What it reports |
| --- | --- | --- |
| `muster` | Muster | Each git checkout's remote, its counts of staged, modified, untracked, and conflicted files, stashes, and worktrees, and each branch's name with how far it is ahead of or behind its upstream |
| `tally` | Tally | Each agent conversation's tokens by model and minute, the work it belongs to, what it used (skills, commands, and tools by name and count), the turns that started work, and the plugins installed, from Claude Code's transcripts, Ion's conversations, and T3 Code's threads; titles, ids, and counts, never a prompt or a reply. The first report sends the machine's whole history, a part at a time; the reader keeps its place and its unsent parts in the user configuration folder, `tally/reader` |
| `toolshed` | Toolshed | The machine's host name, each AI agent or assistant app and command line (every copy, its version, and how it was installed, from the installs the OS records), each plugin and the marketplace it came from, the skills and agents placed outside a plugin, and each MCP server a harness is wired to, by name and host |
| `vantage` | Vantage | The machine's host name, how many processor cores, how much memory, and how much disk it has, and how much of each is in use; no process, no file name |

## The guarantees

- **No commands.** Tender asks a member one question and sends one
  report. Nothing sends Tender a command or a query, and it never writes
  to a catalog. `tender token` answers only the person's own programs on
  the machine, and sends nothing anywhere.
- **It installs only what the estate signed.** Tender keeps a machine's
  tools only where its own settings hold the estate's public key, and only
  from a list signed with that key, each file checked against the list's
  digest. Toolshed says who holds a tool. It cannot say what a tool is.
- **Names and counts.** Tender refuses to send a report whose JSON holds
  a string longer than 512 bytes, and logs which reader it refused. A
  reader never sends a file's name or contents, a path above a folder, a
  commit message, or a secret.
- **Off until given an address.** A reader with no address in
  `tender.yaml` reads nothing and sends nothing.
- **It asks before it sends.** A member that says no, or takes a report
  version this build cannot write, hears nothing until it is asked again.
- **The key stays put.** Tender signs with the key in the operating
  system's store and never copies it out. Where there is no store, it
  uses a key file only its user can read.
- **It never picks its own release.** Whatever installed Tender installs its
  next one: device management, a person, or the signed list, when that names
  Tender. A run that finds a new build in its place becomes it.

## How a request is proven

Every request carries one header:

```
Authorization: Device <compact JWS>
```

The JWS is signed with the device's key (`ES256`, or `PS256` for an RSA
key), has `typ` `tender+jwt`, and carries the certificate chain in `x5c`,
the device certificate first, never the root. Its claims bind it to one
request and a life of five minutes:

| Claim | Meaning |
| --- | --- |
| `aud` | the member's origin, such as `https://muster.example.com` |
| `htm`, `htu` | the method, and the URL without its query |
| `bh` | base64url SHA-256 of the body |
| `iat`, `exp` | issued now, expires within 300 seconds |
| `jti` | 16 random bytes, so a member refuses a replay |

It is not a TLS client certificate, so it passes every front door and
proxy an estate runs. The member's door checks it; for a Go member, that
is `github.com/orchard-suite/platformkit/v3/device`.

## The two calls

A member that takes a reader serves both under
`/tender/v1/readers/<reader>`.

- **Ask.** `GET` carries `Tender-Versions: 1, 2`, the report versions
  the reader can write; a member answers one of them, and an ask without
  the header is from a Tender that writes version 1. It answers
  `{"accept": true, "version": 1, "every": "15m"}` or
  `{"accept": false, "retry": "6h"}`. An answer may add `look`: what the
  member asks its reader to look for, beside the reader's settings in
  `tender.yaml`. Toolshed's names the command lines and apps its shed
  admits, with the other names each is installed under
  (`{"clis": ["pim"], "tools": [{"name": "pim", "kind": "cli"}]}`).
- **Post.** `POST` sends
  `{"reader": "muster", "version": 1, "at": "...", "report": {...}}`.
  `204` takes it. `409` with `{"version": N}` makes Tender ask again. A
  5xx or a network failure keeps the report and sends it again with
  backoff, from 30 seconds doubling to 30 minutes; a newer report replaces
  one that waits.

## Configure

`tender.yaml` lives in the user's config folder:

| OS | Config | State and logs |
| --- | --- | --- |
| macOS | `~/Library/Application Support/tender/` | the same; logs in `~/Library/Logs/tender/` |
| Linux | `$XDG_CONFIG_HOME/tender/` | `$XDG_STATE_HOME/tender/` |
| Windows | `%APPDATA%\tender\` | `%LOCALAPPDATA%\tender\` |

`TENDER_CONFIG` names another file.

An estate's device management puts its own settings in one file for
every person on the machine. That file wins: its identity, when it names
one, and every reader it names replace the person's. A person keeps only
the readers it does not name. `TENDER_MACHINE_CONFIG` names another file.

| OS | Machine settings |
| --- | --- |
| macOS | `/Library/Application Support/tender/tender.yaml` |
| Linux | `/etc/tender/tender.yaml` |
| Windows | `%ProgramData%\tender\tender.yaml` |

```yaml
identity:
  issuer: "CN=Example Devices Issuing CA"   # pick the store identity this issuer signed
  # or, where the OS has no store: key: <path>, cert: <path>
readers:
  muster:
    address: https://muster.example.com      # no address: the reader is off
    settings: { roots: ["~/source"], ignore: ["node_modules"] }
  tally:
    address: https://tally.example.com
    settings: { route: ai.example.com }        # only the work this AI gateway served; or except:, or neither
  toolshed:
    address: https://toolshed.example.com
    settings:
      clis: [hedge]                           # more command lines to look for
      keep: { keys: ["<public key>"] }        # keep the person's tools; see below
  vantage:
    address: https://vantage.example.com      # takes no settings
```

- `identity.issuer` is a distinguished name. Every attribute it names
  must be in the certificate's issuer; order and case do not matter.
  Tender picks the newest certificate from that issuer that is valid now,
  is for client authentication, and names a person the way a member's
  door reads one: an email address, else a user principal name, in the
  subject alternative names. A certificate that names only the machine,
  such as a device management device certificate, is never used.
- On macOS Tender looks in the person's keychain search list; the key may
  be in the keychain or the Secure Enclave. Tender never shows a keychain
  dialog: a key whose access list leaves Tender out is refused, and the
  report fails with that error instead of asking for a password. On Windows it looks in
  `CurrentUser\My`; the key may be in the TPM or the software store. On
  Linux, and wherever `key` and `cert` are set, it reads a PEM key file,
  which must be readable by its user alone, and a PEM cert file that may
  hold the intermediates after the device certificate. With neither set
  on Linux, it reads `device.key` and `device.crt` in its state folder.
- A changed `tender.yaml` takes effect within five minutes.

### Keep the person's tools

With a key under the toolshed reader's `keep`, Tender asks Toolshed every
three minutes which tools its person holds. It gets the missing ones, takes
away the ones that are no longer theirs, and does nothing else. `keys` are
the estate's public keys, P-256, as PEM or the base64 inside it; two are for
the time one replaces the other. `bin` names another folder for command
lines.

| Tool | Where it goes |
| --- | --- |
| Claude Code plugin | Tender's own marketplace, `toolshed`, in its state folder |
| Skill, agent | The harness's folder, such as `~/.claude/skills`; a person's own of the same name is moved beside, to `skills-replaced` |
| Command line | macOS: `/usr/local/toolshed/bin` when device management made it for the person, else `~/.local/bin`. Linux: `~/.local/bin`. Windows: `%LOCALAPPDATA%\Toolshed\bin`, which Tender puts on the person's PATH |

A machine that cannot reach Toolshed goes on with what it has. Tender
leaves alone everything it did not put there, but for a skill an estate's
installer marked as its own.

Claude Code starts with the person's plugins because its managed settings
name Tender as the program to ask, under the name `claude-policy`:

```json
{ "policyHelper": { "path": "/usr/local/bin/claude-policy", "timeoutMs": 10000, "refreshIntervalMs": 60000 } }
```

`claude-policy` is a copy of `tender`, or a link to it. It reads what is on
the disk and never the network, and answers with the managed settings that
named it plus the person's plugins. It turns off a plugin's copy from an
older marketplace only where the person's Claude Code folder has one, since
a managed "off" from any marketplace also stops Claude Code from testing
that plugin in its own repository. An open conversation asks again each
minute. Claude Code does not start when that program is missing, so an
installer names it only once it is there and answers. Whatever is wrong,
`claude-policy` answers `{}`, and the estate's settings apply as they are.

### Sign-in

`tender token <service>` prints the person's own short-lived token for a
service, from the operating system's sign-in broker: the Enterprise SSO
extension on macOS and the Web Account Manager on Windows. The broker
signs the person in silently, with the sign-in the device already holds,
so the identity provider's conditional access sees the device behind every
token. A program on the machine calls it in place of a key kept in a file:
a model tool's credential helper, or a plugin's header script. It prints
the token alone and logs the service and when the token ends, never the
token.

```yaml
signin:
  authority: https://login.microsoftonline.com/<tenant id>
  client: <the public client the estate registered for its machines>
  # redirect: the broker's default (macOS: msauth.com.msauth.unsignedapp://auth)
  services:                                  # name: scopes, space separated
    https://ai.example.com: api://ai.example.com/.default
    https://vantage.example.com: api://vantage.example.com/access
```

Name a service by its origin. The suite's plugins ask Tender for the
origin they connect to, so a token only goes to a service the estate
named for it.

The machine's `signin`, when it names one, wins whole. The client is a
public client with the broker's redirect URIs, consented to each service's
scopes. Tender carries Microsoft's MSALRuntime library (MIT) for macOS
and Windows, writes it to its state folder under its own hash the first
time, and loads it from there. Linux has no broker Tender reaches; the
command says so.

## Install

macOS and Linux:

```bash
curl -fsSL https://raw.githubusercontent.com/orchard-suite/tender/main/install.sh | sh
tender install     # a LaunchAgent on macOS, a systemd user unit on Linux
```

Windows (PowerShell):

```powershell
irm https://raw.githubusercontent.com/orchard-suite/tender/main/install.ps1 | iex
tender install     # a scheduled task at this user's logon
```

The scripts check the download against `SHA256SUMS`, and `SHA256SUMS`
against the release workflow's keyless signature. They need `cosign` for
that and stop without it; `UNSIGNED=1` goes on without the signature. Each release is also one signed OCI artifact,
`ghcr.io/orchard-suite/tender:cli-<version>`, for an estate's forge to
verify and serve.

`tender uninstall` removes the service.

A person has one `tender run` at a time. A run holds a lock in the state
folder, and a new run stops the one that holds it and takes its place, so
after an update the new build is the one left running. On Windows,
`tender install` and `tender uninstall` also end every run the task
started: ending a scheduled task ends its console host, not the Tender
inside it. Install ends every run of the program's path but itself, even
one whose file an update renamed while it ran, then starts the task
again, and prints each run it found and what it did.

An administrator, or the estate's device management, runs it for every
person instead: `tender install --all-users` writes a LaunchAgent in
`/Library/LaunchAgents` and starts it for every person signed in now; on
Windows, a scheduled task at anyone's logon, for each member of Users,
started now; on Linux, a user unit in `/etc/systemd/user`, enabled for
every person at their next sign-in. It takes the place of a person's own
service, which has the same name. `tender uninstall --all-users` removes
it. It installs only a program an administrator alone can replace, so put
`tender` in a folder of theirs first: `/usr/local/bin`, or one under
`C:\Program Files`.

On macOS, run it as often as you like. A run already on this build is
left alone, and one on an older build is restarted. Install waits for
launchd to run Tender in each session and fails, with launchd's own
reason, when launchd will not; it does not report success while launchd
drops the job. For each person signed in it prints whether Tender runs and
how each reader's last send went, so device management's script output
shows why a machine is silent. Releases are signed and notarized. Newer
macOS will not start an all-users LaunchAgent that device management has
not approved: launchd logs "Unable to verify trusted spawn". Approve it
with a background services profile (`com.apple.servicemanagement`) whose
rules name the label `io.github.orchard-suite.tender` and the team that
signs the release.

## Enroll, for an estate without device management

An estate whose device management issues certificates needs nothing more:
Tender finds the certificate by its issuer, and device management renews
it. An estate with none runs a small authority, [step-ca], with an OIDC
provisioner, and each person enrolls each machine once:

```bash
tender enroll --ca https://ca.example.com --fingerprint <root sha256>
```

Tender opens the browser for the person to sign in (the authorization code
flow with PKCE, on a loopback redirect), makes a new key in the store (the
Secure Enclave where the build may use it, else the login keychain; the
TPM where Windows has one, else the software store; a key file on Linux),
and hands the authority a signing request naming the device (CN, the host
name) and the person (one SAN email, from the sign-in, or `--email`). The
signed certificate is kept beside its key. `--fingerprint` pins the
authority's root when its TLS is under that root; leave it out when the
system trusts the authority.

`tender run` renews the certificate it enrolled when less than a third of
its life is left. `tender renew` does it now if it is due; `tender renew
--force` does it whatever is left. A certificate device management issued
is never renewed by Tender.

Renewal is a `POST` to step-ca's `/1.0/renew` with `Authorization: Bearer
<token>`, never TLS client authentication, so it works when a proxy ends
TLS in front of the authority. The token is what `step ca renew
--mtls=false` sends: a JWT signed by the current certificate's key, in
the store where it lives, with the chain (leaf first, no root) in its
`x5cInsecure` header and the claims `iss` `step-ca-client/1.0`, `sub` the
certificate's common name, `aud` the renew URL, `iat`, `nbf`, `exp` (five
minutes), and `jti`.

What an estate sets on its step-ca:

- **The provisioner allows renewal.** Leave `claims.disableRenewal` unset
  or `false` on the OIDC provisioner. To let a machine that was off past
  its certificate's end renew without enrolling again, set
  `claims.allowRenewalAfterExpiry: true`.
- **The template keeps the request's subject and the person's email, for
  client authentication.** step-ca's default OIDC template names the
  certificate after the token, not the request. Renewal also needs the
  digital signature key usage: step-ca refuses a renewal token whose
  certificate cannot sign.

  ```json
  {
    "subject": {{ toJson .Insecure.CR.Subject }},
    "sans": {{ toJson .SANs }},
    "keyUsage": ["digitalSignature"],
    "extKeyUsage": ["clientAuth"]
  }
  ```

- **`dnsNames` holds the name Tender reaches it by.** step-ca takes a
  renewal token only when its `aud`, `https://<name>/1.0/renew`, names one
  of the authority's `dnsNames`. Behind a proxy, that is the public name.
- **The proxy passes `/1.0/renew` and its `Authorization` header** on to
  step-ca unchanged.

[step-ca]: https://smallstep.com/docs/step-ca/

## Commands

| Command | What it does |
| --- | --- |
| `tender run` | Ask, read, and send for every reader, on the members' schedules, and keep the person's tools, forever |
| `tender once` | Do all of that once now, and print what was done: names and counts |
| `tender status` | Print the identity (issuer, subject, expiry), the readers, how each last went, and the tools it keeps |
| `tender enroll --ca <url>` | Sign in and get a device certificate from the estate's step-ca |
| `tender renew [--force]` | Renew the certificate Tender enrolled |
| `tender token <service>` | Print the person's token for a service `signin` names, from the OS sign-in broker |
| `tender install`, `tender uninstall` | Add or remove this user's service |
| `tender version` | Print the version |

Logs are JSON lines in the log folder, `tender.log`, with one older file
kept as `tender.log.1`.

## Build

```bash
make          # build and install ~/.local/bin/tender
make check    # gofmt, vet for every OS, and every test
```

On macOS the keychain lets only the program that made a key use it, and it
knows a program by its signature. A release's macOS builds are signed with
a Developer ID under the identifier `io.github.orchard-suite.tender`, so
once a person lets Tender use its key, every later release may too. An
unsigned build would ask again after each update, and wait for an answer.
The release reads the Developer ID from the repository secrets
`MACOS_SIGNING_P12` (the `.p12`, base64) and `MACOS_SIGNING_P12_PASSWORD`.
`make` signs the same way when the Mac it runs on holds a Developer ID.

The sign-in library is fetched at build time, never kept in git:
`scripts/msalruntime.sh` takes each platform's library from the
`pymsalruntime` wheel pinned in `scripts/msalruntime.txt`, checks the
wheel's sha256, and on macOS signs the library again with the same
Developer ID, so the hardened runtime lets tender load it. `make` fetches
this machine's; the release fetches macOS's and Windows's and builds both
on the Mac. A build without it answers `tender token` with no broker.

## License

MIT.
