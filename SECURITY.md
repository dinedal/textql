# Security

Report a suspected vulnerability privately using [GitHub's vulnerability reporting form](https://github.com/dinedal/textql/security/advisories/new). Include the TextQL version, OS and architecture, a minimal reproduction with synthetic data, and the expected and actual behavior. Do not put secrets or unpublished vulnerability details in public issues.

Security fixes target the current stable release line. Use the latest patch version. TextQL executes SQLite statements locally with the permissions of the invoking user. Only run SQL scripts and native extensions you trust. A container can still access the files you mount into it.
