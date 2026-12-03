# Hub identity route

HUB28, D-68. A client that takes the base address from a chosen agency must be able to tell, before it sends an email, that the address is a hub of that agency's kind and name.

`GET /agency` answers without a session:

```json
[{"kind": "school", "name": "Health program"}]
```

- One row per agency on the hub, in the registry's order. A hub with one agency answers a list of one; the route never picks one.
- Each row holds `kind` and `name` only, read from the same instance record that `GET /instances` lists after sign-in. No ids, counts, members or other fields.
- `kind` is empty when the agency has none set.
- It reads no body. The anonymous body cap that guards every route still applies and is covered in `misuse_anonymousdoorcaps_test.go`.

Open point for the owner: the route lists every agency, including ones not listed in the directory (`Listed` false). Narrowing it to listed agencies would hide unlisted names but would also stop an app from confirming an agency it reached by invitation.
