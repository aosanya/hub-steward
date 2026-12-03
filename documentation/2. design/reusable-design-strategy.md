# One platform, many applications: the reusable design

Status: draft for the owner, 2026-12-02. The decisions it rests on are in the
hub's rule store (D-70 to D-98, tag `penpapertablet`). The list of nouns in
section 3 is a proposal and is not yet confirmed.

## 1. The idea

Hub Steward is one platform. An application on it, such as PenPaperTablet,
the law firm or the municipality, is not new code in the hub. It is an
agency: a JSON template that names the roles, the kind of group, the forms,
the books and the limits, plus an app that shows the words of that domain.

So the hub and the backends it uses know nothing of children, lessons or
apprentices. They know groups, seats, entries, forms, records and files. A
second application is a second template and a second app, not a second hub.

## 2. Three rules

| Rule | What it means | Decision |
| --- | --- | --- |
| Neutral names | No domain word in a route, table, record kind or setting key. The catalog's own test is the check: would a librarian recognise it? The domain's words live in the agency JSON and in the app. | D-95 |
| The form holds the structure, the catalog holds the data | A form says what is asked. What was answered, marked and counted is kept as catalog records, written by the form's landing. | D-70 |
| A second domain checks every design | Each hub design page says in a table how a trade workshop is served by the same routes, records and settings. A word that only one domain needs moves into the agency JSON. | D-96 |

## 3. The nouns (proposed)

The right-hand columns are two domains side by side. The trade workshop is an
illustration only: no such agency exists yet.

| Noun | What it is | Held by | PenPaperTablet | Trade workshop |
| --- | --- | --- | --- | --- |
| Group | People working together under a leader | actor: group | a class or a family | a cohort |
| Seat | A person's place in a group, with a kind | actor: seat | learner, teacher, tutor | apprentice, mentor |
| Responsible adult | Who answers for someone who cannot | actor: delegation (D-88) | guardian | sponsor or employer |
| Set | What is offered: a lesson, and a book that lists lessons | catalog: entry (D-92) | a lesson, a book | a job card, a course |
| Task | The structure of what a person is asked to do | forms: form and questions | a page of sums | a checklist of criteria |
| Work | What a person submitted, text and photos | catalog: record, landed by a form | answers and a photo of the paper | notes and photos of the made piece |
| Mark | A mentor's verdict on each criterion, every one kept | catalog: record (D-71) | tick or cross per sum, with a comment | pass or redo per criterion |
| Standing | Where a person is: attempts and a running tally | catalog: record (D-72, D-79) | a level per concept | competence per skill |
| Settings | The limits an agency sets | agency JSON, written into catalog settings (D-83) | window size, days a photo is kept | the same keys, other numbers |
| Signal | A message to a person | comm | the warning before a photo is deleted | a job card falling due |

## 4. How the data is kept neat

| Question | Answer | Decision |
| --- | --- | --- |
| How is a person's record found? | The person alone is the holder; the rest of the key (an attempt, a week, a book) is the scope. Listing or erasing one person is an exact match. | D-75 |
| What happens when a mark changes? | The latest is kept as the current mark and every mark is also kept as its own row. | D-71 |
| How many attempts are kept? | A rolling window per person and concept, 100 to start, set in the agency JSON. Attempts that drop out are folded into a running tally. | D-72, D-79 |
| What if a lesson is edited later? | Not once people have used it. A change is a new entry that names the one it replaces; work stores the exact entry. | D-82, D-93 |
| Where do lessons live? | One entry per lesson. A book is an entry that lists its lessons. | D-92 |
| Where are photo bytes? | In the database, in their own declared table, behind the files backend, never inside a record. A photo is shrunk to 5 MB, never judged for quality. | D-83, D-98, D-69 |
| Who sets the numbers? | The agency JSON gets a settings block; the importer writes it into the catalog settings. | D-83, D-87 |

## 5. What the platform promises about a person's data

| Question | Answer | Decision |
| --- | --- | --- |
| Who can read a child's records? | The child, their responsible adult, and the mentor of a group the child is seated in. Admins cannot. | D-73 |
| How does a child sign in? | A short code and a 4-digit PIN, the PIN held only as a hash in a hub-owned table. | D-94 |
| Who is the responsible adult? | An actor delegation of an agency-named kind from the adult to the child. | D-88 |
| Consent | Collected outside the app for now; the app shows everything and records start at once. | D-91 |
| Withdrawal | Everything of the child is erased: records, photos, PIN, sign-in code, seat and the child's name. The adult keeps their account and the agency keeps one line: consent withdrawn, by whom, when. | D-74, D-89, D-85 |
| Export | The responsible adult only, up to 200 MB with an until date to export in parts. Each export is logged with no child data. | D-81, D-87, D-97 |
| Photo life | Deleted 30 days after marking, or 90 days after sending when never marked; the adult is warned 7 days before. | D-77, D-80, D-87 |
| A mentor leaves | Their name stays on the marks they gave. | D-78 |
| A child moves agency | Nothing crosses between agencies; the adult exports. | D-84 |

## 6. Adding a new domain

1. Write the agency JSON: the roles and seat kinds, the one kind of group, the
   forms that ask the questions, the lessons and books, and the settings block.
2. Name the kind of the responsible-adult delegation and the roles that mark.
3. Build the app labels: the domain's words for group, seat, set and task.
4. Run the second-domain check of D-96 on any new hub page.
5. Change a backend only when the need has a neutral name; then it is a
   sibling change with a tag that the hub imports, never a copy in the hub.

## 7. Where it stands

Nothing below is merged to a main branch, pushed or tagged on a remote. The
sibling tags are local, so the hub cannot build for anyone else until the
owner merges those branches and pushes the tags. No test has been run on a
live Postgres.

| Piece | State | Where |
| --- | --- | --- |
| Emailed sign-in creates the account, agency address check, group leader seat, agency template, tutor seat, settings per group | Built, tests pass on the memory backend | HUB27, 28, 38, 37, 31, 33 |
| Child sign-in by code and PIN | Built | HUB29, commit 57ae11ea |
| Marks as catalog records, history, who may mark | Built | HUB34, commit 971eaf17 |
| Catalog: list, erase and trim one holder's records | Built, local tag v0.2.0 | ISS-303 |
| Agency JSON settings block and importer | Built | ISS-305, commit 6cfe3a48 |
| Files backend: database byte store and delete | Built, local tag v0.1.0 | ISS-305 |
| Design pages: tally and photo expiry, export, responsible adult | Written | branches iss-304-305-design and guardian-relation-design |
| Delegation kind and accepted state, erase of a person (actor) | Built, local tag v0.2.0 | ISS-306, actor backend |
| Catalog add-in-place and find by tests on the data | Built, local tag v0.3.0, Postgres not run | ISS-305, TD-7897 and TD-7898 |
| Hub writer: holder and scope from a landed record | Built (commit e9ce0a4f), then fixed so the holder is the signed-in member and never an answered value (commit 91c2b4e3) | ISS-303 TD-7880, ISS-308 |
| Landed record carries form id and question versions | Built, local tag v0.2.0 on the forms backend | ISS-307 |
| Mount the files backend and shrink photos | Being built | ISS-305, TD-7896 |
| Tally on each attempt, photo expiry step, export route, warning, consent erase, guardian check | Not started | ISS-305, ISS-304, ISS-306, ISS-307 |

## 8. Not decided, not checked

- The nouns in section 3 are a proposal. The HUB31 and HUB33 branches still use
  domain words and need neutral names before they merge (D-95).
- D-76 is only proposed: one kind of record from one form, a choice landing as
  its id and label, the catalog record being the copy the apps read.
- Open numbers and questions: one export per child per hour; what the child's
  app shows once consent is handled in the app; how long the withdrawal note is
  kept; whether a mentor can erase their own name.
- The law firm, the municipality, the MAIIC and the IAS agencies have not been
  read against these nouns. The trade workshop is the only second domain tried,
  and only on paper.
