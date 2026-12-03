# Tools

Every tool is read-only and takes an optional `connectionId`, which it ignores. Objects marked EJSON accept [Extended JSON](https://www.mongodb.com/docs/manual/reference/mongodb-extended-json/), such as `{"$oid": "..."}` and `{"$date": "2026-01-02T03:04:05Z"}`. Documents come back as relaxed Extended JSON.

Results that carry database data have two text blocks: a description, then the data inside an untrusted-data wrapper (`<untrusted-user-data-…>` tags). Errors come back as `Error running <tool>: <message>`. [design.md](design.md#deviations-from-upstream) lists where a tool differs from mongodb-mcp-server.

## Metadata

### list-databases

No arguments. Returns `[{"name", "size"}]`, where `size` is the size on disk in bytes.

### list-collections

| Argument | Type | |
|---|---|---|
| `database` | string | required |

Returns `{"database", "collections": [{"name"}]}`, in the server's order.

### collection-indexes

| Argument | Type | |
|---|---|---|
| `database`, `collection` | string | required |

Returns `[{"name", "key"}]`. A missing collection is an error.

### collection-schema

| Argument | Type | |
|---|---|---|
| `database`, `collection` | string | required |
| `sampleSize` | integer | documents to sample with `$sample`; default 50, at most 50000 |
| `responseBytesLimit` | integer | bytes of sampled documents to read; default 1 MiB, capped by `MDB_MCP_MAX_BYTES_PER_QUERY` |

Returns `{"database", "collection", "schema"}` in mongodb-schema's simplified format: each field has `types`, most frequent first, and each type has a `bsonType` (`Number` for 32-bit integers and doubles, `Long`, `String`, `Document`, `Array`, ...). Documents have `fields`, and arrays have the `types` of their elements.

### collection-storage-size

| Argument | Type | |
|---|---|---|
| `database`, `collection` | string | required |

Returns the uncompressed data size from `collStats` as text, such as ``The size of the requested namespace is `1.76 MB` ``. A missing collection is an error.

### db-stats

| Argument | Type | |
|---|---|---|
| `database` | string | required |

Returns `{"database", "stats"}`, where `stats` is the `dbStats` reply.

### explain

| Argument | Type | |
|---|---|---|
| `database`, `collection` | string | required |
| `method` | array of `{"name", "arguments"}` | required; the first element is used. `name` is `find` (`filter`, `projection`, `sort`, `limit`) or `count` (`query`) |
| `verbosity` | string | `queryPlanner` (default), `executionStats` or `allPlansExecution` |

Returns `{"database", "collection", "plan"}`. `executionStats` and `allPlansExecution` run the query under `maxTimeMS`, so they need MongoDB 3.4 or later.

## Read

### find

| Argument | Type | |
|---|---|---|
| `database`, `collection` | string | required |
| `filter` | EJSON object | the query filter |
| `projection` | EJSON object | values are 0, 1, true, false or a `$slice`, `$elemMatch` or `$meta` document |
| `sort` | EJSON object | in order; directions are `1`, `-1`, `"asc"`, `"desc"`, `"ascending"`, `"descending"` or `{"$meta": ...}` |
| `limit` | integer | default 10, capped by `MDB_MCP_MAX_DOCUMENTS_PER_QUERY` |
| `responseBytesLimit` | integer | default 1 MiB, capped by `MDB_MCP_MAX_BYTES_PER_QUERY` |

The description reads `Query on collection "<c>" resulted in <N> documents. Returning <k> documents`, and names any limit that cut the result short. `<N>` comes from a count that runs beside the query and reads "indeterminable number of" if it fails or times out.

### count

| Argument | Type | |
|---|---|---|
| `database`, `collection` | string | required |
| `query` | EJSON object | the query filter |

Returns `Found <N> documents in the collection "<c>"`. Without a query, it counts every document, which reads the whole collection. Use `estimated-count` for that.

### estimated-count

| Argument | Type | |
|---|---|---|
| `database`, `collection` | string | required |

Returns the collection's document count from its metadata, without reading documents.

## Guards

- **Server-side JavaScript:** `find`, `count` and `explain` reject `$where`, `$function` and `$accumulator` anywhere in a filter, projection or query.
- **Expressions:** they also reject `$expr` anywhere, and projection values other than the ones listed under `find`.
- **Index check:** with `MDB_MCP_INDEX_CHECK=true`, `find` and `count` first explain the query and refuse it if the winning plan uses no index (no `IXSCAN`, `COUNT_SCAN` or `IDHACK` in its `inputStage` chain). A plan that combines several indexes, such as an `$or`, counts as not using one.
