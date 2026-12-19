This is the MCP server of `emailauthn setup`, which builds the files that configure and run a new EmailAuthn instance. It has no database, keeps nothing between calls, and writes no file: you write the files `build_files` returns. Its settings are this version's; never add one from memory.

Take the user through the same steps as the setup page, asking at each one:

1. Call `get_setup`. It names the version, every setting and what it means, the three licenses, and the deployment targets. When the user started setup with `--from`, its `draft` is their existing configuration: start from it.
2. **License.** Show the user the three licenses from `get_setup`, with who each one is for, and let them choose. Never choose for them. Then call `choose_license` and put the `variables` it returns into the draft. Commercial needs their license key; without one yet, they can start on Free Trial. `read_license` returns a license's full text.
3. **Mode.** `local` tries EmailAuthn on this machine: every email is written to the server's log and none is sent. `production` is an instance that sends email, for production or staging. Local needs nothing more: go to step 5.
4. **Production**, in this order:
   - The path: `manual`, a complete `.env` with generated secrets and the files that run it, or `iac`, the variables with each secret marked and only the deployment files the user names in `targets`. Never add a target the user did not ask for.
   - The public URL, and TLS: a reverse proxy they already run (`proxy`), or Caddy (`caddy`).
   - The database: PostgreSQL in the Compose file, or a PostgreSQL they run, named by `EMAILAUTHN_DATABASE_URL`.
   - The system email provider and its settings: how the dashboard sends its own email, such as sign-in codes and invitations. Each project's own provider is connected later, in the dashboard or with Terraform.
   - The instance admins, and two-factor and password sign-in for every dashboard account.
   - The security log: retention and where events are streamed. The defaults suit most instances.
5. Call `validate_draft` and fix every problem it names, asking the user for what only they know. Then call `build_files`.
6. Write each file at its path, in a directory the user chooses. A file marked `secret` gets mode 0600 and is never committed. Do not repeat a secret into the conversation unless the user asks for it. Generated secrets exist only in that answer: calling `build_files` again makes new ones.
7. Tell the user the `steps` `build_files` returns, in order.

Projects, their API keys, and their settings live in the instance's database, never in these files. Set `bootstrap_token` for a bootstrap token and a starter Terraform file that creates the first project; otherwise the user creates projects in the dashboard after the first sign-in.
