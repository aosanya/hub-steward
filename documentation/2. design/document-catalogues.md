# Catalogues of documents, with a permission on each entry

Status, 2026-12-04: built in the hub (`code/wakala-api`) on the catalog and permissions modules as they are. No app calls these routes yet.

An agency keeps lists of JSON documents that its people write and share: each list is a catalogue, each document an entry. The hub reads nothing inside a document.

## Declaring them

An agency file carries a `catalogues` section:

```json
"catalogues": [
  {"name": "shelf", "title": "Shelf", "entries": [{"slug": "first", "name": "First", "doc": {"n": 1}}]}
]
```

| Rule | |
|---|---|
| `name` | A small letter followed by up to 19 small letters or digits, once in the file |
| `title` | Needed |
| An entry | A slug of small letters, digits and dashes (64 at most), a name and a JSON object |
| A bad section | The import is refused with 400 and no agency is made |
| Starting entries | Written at import, the importer as their writer; they count towards the file's entity limit |

The names are kept in the catalog setting `document_catalogues` on the `forms` mount. Each catalogue is a catalog mount of its own, named `doc` plus the name, so it never shares a table with a catalogue the hub already mounts. There is no route that declares a catalogue after the import.

## Routes

All under `/instances/{id}/catalogues/{name}`, signed in. They need the `forms` module. A catalogue that is not declared answers 404.

A composer is the agency's owner, or someone who may aim a form (`forms.target.create`, permission code `form.manage`).

| Route | Who | Answer |
|---|---|---|
| `GET /entries?offset=` | A composer | `{items, next_offset}`, the entries the caller sees, 100 read at a time |
| `GET /entries/{slug}` | A composer who sees it | `{slug, name, doc, written_by, may_change, updated_at}` |
| `PUT /entries/{slug}` with `{name, doc}` | New: a composer. Existing: a composer holding the permission, or the owner | 201 or 200 |
| `DELETE /entries/{slug}` | A composer holding the permission, or the owner | 204 |
| `GET /entries/{slug}/keepers` | The writer or the owner | `{items}`, the ids that hold the permission |
| `PUT` and `DELETE /entries/{slug}/keepers/{actor_id}` | The writer or the owner | 204 |
| `PUT /copies/{subject}/{person_id}` with `{doc}` | The owner, or a composer who leads a group the person is a member of | 201; 409 when there is one already; 404 when the subject is no form of the agency |
| `GET /copies/{subject}/{person_id}` | That person, or whoever may write it | `{subject, person_id, doc}` |

## Who sees an entry

The owner; its writer; a holder of its permission; anyone sharing a group with its writer; and every composer when the agency's owner wrote it, which covers the starting entries. Anyone else gets 404.

## The permission

Writing a new entry grants the writer the role `document_keeper` (`catalog.entry.upsert`, `catalog.entry.delete`) on the record `catalog/{catalogue}/{slug}`, in the agency's partition. The writer or the owner grants it to a member of any group, and withdraws it. A holder changes and removes the entry but grants it to nobody. A change keeps the first writer. Removing an entry ends its grants.

## A person's copy

A copy is a catalog record whose subject is a form and whose holder is the person. It is written once. The check and the write are held under one lock in the server process, so two servers over one database could still both write.

## Limits

- Permissions are mounted when `PERMISSIONS_INSTANCE` or `PERMISSIONS_SPEC` is set, and are kept in the hub's own database unless `PERMISSIONS_DATABASE_URL` names another. Without them only the owner writes: a new entry from anyone else, and every keeper route, answers 503.
- A removed entry's slug is not used again.
- Seeing and listing check each entry's writer and groups one by one.

## Tests

`internal/api/http/document_catalogues_test.go`, on the memory backend.
