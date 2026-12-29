# Rollroom memory bank

Read this first, then productContext, systemPatterns, techContext, activeContext
and progress. Verify the current code and tests before relying on any entry.
Update decisions and release evidence in the same change as the code. Keep
credentials, customer records, payment payloads and private logs out of Git.

The objective is a durable, replicable private research board alongside the
offline simulator and dashboard. Scope includes account onboarding, standalone
test checkout, durable round history, operations and automated regression tests.
Public or real-money wagering is outside the product boundary.

## Why this format

The [Cline memory bank loader](https://www.npmjs.com/package/@nakamurau1/memory-bank-mcp-server)
organizes project knowledge in six Markdown files. The [MCP knowledge graph
server](https://www.npmjs.com/package/@modelcontextprotocol/server-memory)
stores entities, relations and observations. We use Markdown because the
team needs versioned architectural decisions, current tasks and release
evidence that reviewers can diff alongside migrations. No memory server,
personal knowledge graph or additional runtime dependency is needed.
