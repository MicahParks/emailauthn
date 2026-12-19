# Setup MCP server

`emailauthn setup` serves an MCP server for as long as it runs, so a coding agent can build your instance's files with you. The agent asks you each choice the setup page would, checks the draft against the settings of the version setup runs, builds the files, and writes them where you tell it. The files are the same ones the setup page builds: [Self-hosting quickstart](emailauthn://docs/self-hosting/quickstart.md) lists them.

This is not the [MCP server](emailauthn://docs/manage/mcp.md) an instance serves once it runs. That one works on your projects; this one only builds configuration, and it is gone when setup stops.

## Adding it to an agent

Start setup on the machine your agent runs on:

```bash
docker run --rm -p 127.0.0.1:8080:8080 micahparks/emailauthn setup
```

It prints the command that adds its MCP server to Claude Code. Run it as printed:

```bash
claude mcp add --transport http emailauthn-setup http://127.0.0.1:8080/mcp --header "Authorization: Bearer <token>"
```

In another client, add a remote MCP server over HTTP at the same URL, with the same `Authorization` header.

The token is made when setup starts, and setup answers only requests that carry it: what setup is given, and every file it builds, can hold your secrets. Give it to your agent and to no one else. A restart makes a new token: remove the server from your agent (`claude mcp remove emailauthn-setup`) and add it again with the command the new run prints. Setup also answers only requests addressed to `localhost` or a loopback address.

Then ask the agent to set up EmailAuthn, such as "Set up EmailAuthn for production with the emailauthn-setup MCP server." It starts by calling `get_setup` and asks you about the license first.

Setup runs elsewhere too:

- **With an existing configuration.** `--from` loads a `.env` so the agent starts from it: `docker run --rm -i -p 127.0.0.1:8080:8080 micahparks/emailauthn setup --from - < .env`. Names that are not settings of this version are left out, and setup prints them.
- **On a server.** Start setup there and forward its port to your machine: `ssh -L 8080:127.0.0.1:8080 <server>`. The agent on your machine then uses the command setup printed, as above.
- **On another port.** `-p 127.0.0.1:9090:8080` with `docker run`, or `--listen 127.0.0.1:9090` with the binary; the URL changes with it. In the image, setup still prints port 8080, the port inside the container: use the one you published.
- **Under another name.** A request whose `Host` is not on your machine is refused. `--allow-host setup.internal` lets one more name through, for a proxy you run in front of setup. Whoever reaches that name still needs the token to build files or read what `--from` loaded.

## What the agent does

1. Reads the version, every setting and what it means at this version, the three licenses, and the deployment targets.
2. Shows you the three licenses and lets you choose. It never chooses for you. For the Commercial license it needs your license key, which setup verifies on your machine and reads back: the licensee, and the date its updates end. Without a key yet, start on the Free Trial.
3. Asks whether this is local mode on your machine or an instance that sends email. For an instance that sends email: manual or infrastructure as code, and for infrastructure as code which deployment files you want; the public URL and TLS; the database; how the dashboard sends its own email; the instance admins; and the security log.
4. Validates the draft as the server would read it, and asks you for what only you know until nothing is left.
5. Builds the files and writes each one in the directory you choose. A file that holds a secret gets mode 0600.
6. Tells you the next steps, in order.

Setup writes nothing and keeps nothing. Each build generates new secrets, such as the encryption key, and the build is the only copy of them: keep the files the agent wrote.

> **Warning:** Through the agent, the secrets setup generates and the ones you give it,
> such as your email provider's API key, pass through the agent and its model
> provider. When they must not, use the setup page instead, at the link setup
> prints: it builds the same files in your browser.

## Tools

| Tool             | Does                                                                                                                                                                                                                                                                         |
| ---------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `get_setup`      | The version, its image, every setting with its meaning, options, default, and whether it is a secret, the three licenses, the deployment targets, today's date, and the draft to start from: empty, or what `--from` loaded.                                                 |
| `choose_license` | Records the license you chose and returns the settings it sets. It verifies a license key offline and returns its licensee and update end date, and refuses a key that does not verify or a Free Trial that has ended.                                                       |
| `read_license`   | The full text of a license: `commercial`, `community`, or `free-trial`.                                                                                                                                                                                                      |
| `validate_draft` | Every problem with a draft, each naming the setting or choice it is about. Its input describes each setting at this version.                                                                                                                                                 |
| `build_files`    | The files, every value they set with the secrets and generated values marked, and the next steps. With `bootstrap_token`, also a [bootstrap token](emailauthn://docs/self-hosting/bootstrap-token.md) and a starter Terraform file that creates the first project. |

Every tool only reads: none changes anything on your machine or keeps what it was given.
