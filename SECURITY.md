# Security Policy

## Supported versions

The repository is currently a public preview without a supported binary
release. Security fixes target the latest default-branch source.

## Reporting

Do not include credentials, environment files, store domains, resource IDs,
run artifacts, or customer data in a public issue, pull request, screenshot, or
log. Use synthetic reproduction data and GitHub's private vulnerability
reporting channel when available.

Run `npm run scan:public` before sharing a patch. Maintainers can set
`AGENT_SKILLS_FORBIDDEN_TOKENS` to a comma- or newline-separated private list;
the values are checked at runtime and are not committed to the repository.

A finding labelled `<redacted>` means that a file name or directory itself
triggered a rule. Inspect file names and staged paths privately. Fix the
offending path and rerun the check to scan the remaining content. A
`scan-incomplete` result means an input could not be checked. Check local
access to the working tree, Git objects and event file before retrying.
