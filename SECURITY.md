# Security policy

PSH manages instructions that may affect the behavior of AI agents. A private Git repository does not guarantee that its contents are safe, and the application is not a secrets vault or access-control service.

## Reporting a problem

Please avoid public disclosure of sensitive material. If GitHub private vulnerability reporting is enabled, use the repository's **Security → Report a vulnerability** form. Otherwise, open a minimal issue requesting a private reporting channel without exploit details, real-world credentials, private paths, customer data, or a private skill archive.

## Practical precautions

- Use a dedicated private repository, separate from the public PSH tool repository and separate from unrelated sensitive domains.
- Use Git's standard credentials mechanism or SSH agent. Do not put secrets in Git URLs, skill files, profile metadata, or device-local Markdown.
- Review skill instructions and every attachment before installing or pushing. Detection of risky filenames and literal token patterns is a safeguard, not a complete scanner.
- Tracking grants ongoing two-way permission: any writer to a linked source can cause a push, and a trusted remote can change instructions used by the agent. Do not link drafts or sensitive files. Stopping the watcher does not revoke the link; use `psh untrack NAME` on each device. Never pass conversation logs to `notify`.
- Do not rely on profile selection or a shared `.agents` directory as an access-control boundary. Agent discovery behavior depends on client version and configuration.
- Keep Git and your operating system current. Treat the remote, the client runtime, local device, and installed builders as separate trust boundaries.
- If a secret may have been committed or pushed: revoke or rotate it immediately, then follow the guidance of your Git hosting provider for history cleanup. Removing the latest file alone does not erase history.
