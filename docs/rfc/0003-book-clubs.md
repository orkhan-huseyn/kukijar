# RFC 0003: Book clubs

- Status: Proposed
- Date: 2026-12-12
- Design: "Kukijar — app design" canvas (https://claude.ai/artifact/V1GvCuPLpXZ8NqWhcZ48Ff). Artboards: BookClub, BookClub-Join, BookChapter, BookStart. Each has mobile and dark versions.
- Designs still to come: the Reads page in the nav, the host's tools on the club page, and the ISBN field on Start a read.

## 1. Project overview

A book club is a shared read of one book. A full member hosts it. The host gives the book's chapters and a pace. People ask to join, and the host approves them.

Each member gets their own track. The track's roadmap is the book's chapters. Members post kukis chapter by chapter. Each chapter has a page that shows the kukis of all members for that chapter.

A club is a template of a track and a roadmap. The track, the roadmap and the kukis are the ones Kukijar already has. The club adds a schedule, a member list and the chapter pages.

**Reader pass:** a reader cannot post on Kukijar today. When a host approves a reader, the reader gets a pass. The pass lets them post to their club track only. If members value their kukis, the usual probation rules make them a full member.

**Why:**
- People like to read hard books with others. Today they do it in Discord or Goodreads, outside Kukijar.
- A club is the first way into Kukijar without an invite. The host's approval and the probation rules keep it safe.

**Limits:**
- No private clubs. Clubs, chapter pages and kukis are public.
- No chat or comments. Kukis are the discussion.
- No iOS app work. The iOS app and `/api/v1/` do not change.

| Word | Meaning |
|---|---|
| Club, read | A shared read of one book, with a host, chapters and a pace |
| Host | The full member who starts the read |
| Member | A person the host approved. The host is a member too |
| Chapter | One step of the club's roadmap |
| Open chapter | A chapter whose open date has come. Members can post to it |
| Reader pass | Permission for a reader to post to their club track only |
| Request | A person's ask to join, with their answer to the host's question |

## 2. Core requirements

### 2.1 Hosting

- Only a full member with trust 0.8 or more (Steady or Trusted) can start a read.
- A host has at most 1 active read. A read is active from the moment it is created until it ends.
- The host writes one question when they start the read. Everyone who asks to join answers it.

### 2.2 Size

- Up to 40 chapters.
- Up to 30 members. If the host is Trusted (trust 1.5 or more) when the read starts, up to 50 members.
- The cap is set when the read starts. It does not change if the host's trust changes later.
- The host counts as one member. Pending requests do not count.

### 2.3 Schedule

- The host picks a start date and a pace: every week or every 2 weeks.
- Chapter N opens on `start + (N − 1) × pace`. The read ends one pace after the last chapter opens.
- Members can post only to open chapters.
- The schedule is calculated. It is not stored for each chapter.

### 2.4 Joining

- Anyone who is signed in can ask to join. They answer the host's question.
- People can ask to join until the last chapter opens. Then requests close.
- A late member gets the full track. The chapters that are already open are open for them too.
- The host approves or declines. A decline is silent: the request goes away.
- After a decline, the person can ask again after 7 days. After 2 declines for the same club, they cannot ask again.
- Only the host sees the answers. An answer is deleted when the request is decided.
- When the club is full, the Join button is off and says the club is full.

### 2.5 Reader pass

- When the host approves a reader (`can_post = false`), the reader gets a pass and goes on probation.
- With a pass, they can post only to their club track.
- The usual probation rules end it: 3 members valued their kukis, across 2 kukis, and a week since their first kuki. Or the slow route: 5 kukis over 30 days. Nothing folded.
- When probation ends, the pass is not needed any more. The person is a full member and can post anywhere.
- A reader has at most 1 active pass.
- The pass ends when the read ends (normally or early), or when the host removes them. Then they are a reader again. Their track and kukis stay, read-only.
- A later read can give them a new pass.
- People on probation and full members join without a pass. Nothing changes for them.

### 2.6 Club track and roadmap

- On join, the member gets a new track. They pick its name. Its roadmap is the club's chapters.
- The club owns the roadmap. The member cannot edit it.
- The host can rename chapters at any time. The host can add or reorder chapters that are not open yet.
- A chapter with kukis cannot be deleted.
- Every kuki on a club track must have a chapter. The composer selects the latest open chapter.
- Members do not check chapters. Checks are off on club tracks.

### 2.7 Leaving and removal

- A member can leave. The host can remove a member.
- In both cases the track becomes a normal track. Its roadmap becomes the person's own copy, and they can edit it. Their kukis stay on the track.
- Their kukis no longer show on the chapter pages.
- Removal also ends a reader pass at once.
- The host cannot leave their own read.

### 2.8 Ending a read

- A read ends one pace after its last chapter opens.
- The host can end it early. All chapters that are not open yet open at once. Requests close. Passes end.
- A read cannot be deleted.
- If the host deletes their account or falls below Steady, the read goes on with its schedule. Requests close, because no one can approve them.

### 2.9 Book details

- The host can type an ISBN. Kukijar asks Open Library for the title, the authors, the cover and the table of contents.
- Whatever is found fills the form. The host fills the rest by hand.
- The host can always upload a cover. With no cover, the page shows the drawn cover from the artboard.
- The cover from Open Library is copied into our bucket. Pages never link to Open Library.
- A failed or slow lookup (timeout 5 s) never blocks the form.
- Open Library is free and needs no key. Google Books and paid sources are not used.
- Open Library often has no table of contents, and new books are often missing. The form must work well by hand.

### 2.10 Visibility

- Club pages, chapter pages and club kukis are public, also to people who are not signed in.
- Club kukis show in feeds, search and topics like other kukis.
- Requests and answers are visible only to the host.

### 2.11 Notifications

| Event | Who gets it |
|---|---|
| Someone asks to join | The host |
| Request approved | The person |
| Removed from a read | The person |
| Reader pass ended | The person |
| A chapter opens | Every member |

- A decline sends nothing.
- Chapter-open notifications come from the daily cron job.

### 2.12 Platforms

- Web only.

## 3. Core features

### 3.1 Reads page

A new **Reads** item in the nav. It lists reads that take requests: book, host, current chapter, places left. It also shows a **Start a read** button for people who can host. The design comes later.

### 3.2 Start a read (BookStart)

- Fields: ISBN (optional), book title, authors, cover, chapters, start date, pace, the host's question, topics, track name for the host.
- The ISBN field runs the Open Library lookup and fills what it finds.
- Chapter rows: titles only, add, delete, drag to reorder. Up to 40.
- The line under the form shows the end date: "With 14 chapters, the read ends Jul 25."
- The line on top shows whether the person can host and the cap (30 or 50).
- If the person cannot host, the page says why: not a full member, trust below Steady, or a read already active.

### 3.3 Club page (BookClub)

- Cover, title, authors, host, schedule, current chapter.
- "N reading · M places".
- Button, by state: **Join this read**, **Requested**, **Reading · your track**, **Full**, **Requests closed**.
- Chapter list: number, title, kuki count, "This week", or "Opens <date>". The first 8, then "Show all".

### 3.4 Join dialog (BookClub-Join)

- The host's question and an answer field.
- Track name, prefilled from the book title.
- For a reader, the reader pass note: "You don't post on kukijar yet, so this read lets you post to this track only…"
- **Send request**. The button changes to **Requested**.

### 3.5 Host tools on the club page

Only the host sees them. The design comes later.

- **Requests (N):** each request with the person's profile link and answer. Approve or Decline.
- **Members:** the list, with Remove.
- **Edit chapters:** rename. Add and reorder chapters that are not open yet.
- **End the read:** with a confirm step that says what happens.

### 3.6 Chapter page (BookChapter)

- "Chapter 6 of 14 · This week, Mar 22 to Apr 4", title, "N kukis from M readers".
- **Post a kuki to this chapter**, for members, when the chapter is open. It opens the composer on the member's club track with this chapter picked.
- Previous and next chapter links.
- The kukis of current members, newest first. Each shows its track.
- A chapter that is not open shows its open date and no post button.

### 3.7 Composer on a club track

- The step picker shows only open chapters. One is always picked.
- A pass holder sees only their club track in the track picker.

### Not in this release

- iOS app and API.
- Private or invite-only clubs.
- Handing a read to another host.
- More than one active read for a host.
- Chapter dates set one by one.
- Spoiler hiding beyond the open dates.
- Any paid book data source.

## 4. Core components

### 4.1 Data model

One new goose migration. It only adds tables and columns, and raises the roadmap step limit. It does not change existing rows.

```sql
CREATE TABLE clubs (
    id           text PRIMARY KEY,                -- ULID
    slug         text NOT NULL UNIQUE,
    host_id      text REFERENCES users (id) ON DELETE SET NULL,
    title        text NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    authors      text NOT NULL DEFAULT '' CHECK (length(authors) <= 200),
    isbn         text,
    cover_path   text,                            -- in our bucket
    question     text NOT NULL CHECK (length(question) BETWEEN 1 AND 200),
    starts_on    date NOT NULL,
    pace_days    int  NOT NULL CHECK (pace_days IN (7, 14)),
    cap          int  NOT NULL CHECK (cap IN (30, 50)),
    ended_at     timestamptz,                     -- set when it ends early; NULL = by schedule
    created_at   timestamptz NOT NULL DEFAULT now()
);
-- One active read per host is checked in Go: "active" depends on today's date.

CREATE TABLE club_chapters (
    id       text PRIMARY KEY,                    -- ULID
    club_id  text NOT NULL REFERENCES clubs (id) ON DELETE CASCADE,
    position int  NOT NULL CHECK (position BETWEEN 1 AND 40),
    title    text NOT NULL CHECK (length(title) BETWEEN 1 AND 80),
    UNIQUE (club_id, position) DEFERRABLE INITIALLY DEFERRED
);

CREATE TABLE club_members (
    club_id   text NOT NULL REFERENCES clubs (id) ON DELETE CASCADE,
    user_id   text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    track_id  text NOT NULL UNIQUE REFERENCES tracks (id) ON DELETE CASCADE,
    pass      boolean NOT NULL DEFAULT false,     -- joined as a reader
    joined_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (club_id, user_id)
);

CREATE TABLE club_requests (
    club_id    text NOT NULL REFERENCES clubs (id) ON DELETE CASCADE,
    user_id    text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    answer     text,                              -- NULL once decided
    track_name text NOT NULL,
    declines   int  NOT NULL DEFAULT 0,
    status     text NOT NULL CHECK (status IN ('pending', 'declined')),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (club_id, user_id)
);

-- A step on a club track points at its chapter.
ALTER TABLE roadmap_steps ADD COLUMN chapter_id text REFERENCES club_chapters (id) ON DELETE RESTRICT;
CREATE INDEX roadmap_steps_chapter ON roadmap_steps (chapter_id) WHERE chapter_id IS NOT NULL;

-- Books can have 40 chapters; roadmaps allowed 30.
ALTER TABLE roadmap_steps DROP CONSTRAINT roadmap_steps_position_check;
ALTER TABLE roadmap_steps ADD CONSTRAINT roadmap_steps_position_check CHECK (position BETWEEN 1 AND 40);
```

- An approved request is deleted, and a `club_members` row is added in the same transaction.
- Each member's track gets its own `roadmap_steps` rows, with `chapter_id` set. The kuki model does not change: kukis still point at a step with `posts.step_id`.
- The chapter page lists the kukis whose step has this `chapter_id`, from tracks that are still in `club_members`.
- A chapter rename updates the club chapter and the title of every linked step, in one transaction.
- Leave or removal: delete the `club_members` row and set `chapter_id = NULL` on that track's steps. The steps become the person's own roadmap.
- The Down migration drops the new tables and the column. It puts back the 30 limit only if no roadmap has more than 30 steps.
- New notification kinds go into the `notifications.kind` CHECK in the same migration: `club_request`, `club_approved`, `club_removed`, `club_pass_ended`, `chapter_open`.

### 4.2 Go packages

- New package `internal/feature/clubs`, with the same layout as `roadmaps`, and its own entry in `sqlc.yaml`.
  - `Start`: checks the host rules, saves the club and chapters, and creates the host's track and roadmap.
  - `Get`, `List`, `Chapter`: the club page, the Reads page and the chapter page.
  - `Request`, `Approve`, `Decline`, `Leave`, `Remove`, `End`.
  - `EditChapters`: renames, plus adding and reordering chapters that are not open.
  - `MayPost(ctx, tx, userID, trackID, stepID)`: the one check posting calls. It says whether the step is an open chapter, and whether a pass holder posts to their own club track.
  - `OpenToday`: the cron task for chapter-open notifications and ended passes.
  - `Lookup(isbn)`: the Open Library call, with a 5 s timeout. Cover bytes go through `media`.
- `posts`: on create and edit, calls `clubs.MayPost`. This is the only change in `posts`. The `CanPost` check moves from `adapter/web/write.go` into the service, so a pass holder can post to their club track.
- `roadmaps`: `Save`, `Delete` and `SetChecked` refuse a track whose steps have a `chapter_id`.
- `users`: probation checks include pass holders. `EndProbation` also sets `can_post = true`. A new `EndPass` puts a pass holder back to `can_post = false` when the pass ends.
- `notifications`: the 5 new kinds.
- `analytics`: the events in 4.5.

### 4.3 Web routes

| Route | Function |
|---|---|
| `GET /reads` | Reads page |
| `GET /reads/new`, `POST /reads` | Start a read |
| `GET /reads/isbn/{isbn}` | ISBN lookup, returns the form fields (htmx) |
| `GET /reads/{slug}` | Club page, with host tools for the host |
| `GET /reads/{slug}/{n}` | Chapter page |
| `POST /reads/{slug}/requests` | Ask to join |
| `POST /reads/{slug}/requests/{user}/approve`, `/decline` | Host decides |
| `POST /reads/{slug}/leave` | Leave |
| `POST /reads/{slug}/members/{user}/remove` | Host removes |
| `POST /reads/{slug}/chapters` | Host edits chapters |
| `POST /reads/{slug}/end` | Host ends early |

The handlers live in `internal/adapter/web/clubs.go`. `router.go` only registers the routes. `layout.templ` only adds the Reads nav item.

### 4.4 Daily cron

The existing `POST /internal/cron/daily` calls `clubs.OpenToday`:
- sends `chapter_open` to members of reads that have a chapter opening today
- ends the passes of reads that end today

It is safe to run twice on the same day.

### 4.5 Success measures

Headline: the share of pass holders who become full members before their read ends.

Health checks:
- the share of members who post to at least half of the open chapters
- requests to approvals
- kukis for each chapter

PostHog events: `read_started`, `read_join_requested`, `read_joined`, `read_left`, `read_ended`. The existing post event gets `club: true` for club kukis. `probation_ended` gets `via: "club"` for pass holders.

## 5. App and user flow

**Host starts a read**
1. The host opens Reads and taps **Start a read**.
2. They type an ISBN. Title, authors and cover fill in. Chapters are often empty, so they type them.
3. They pick a start date and pace, write the question, pick topics, and tap **Start the read**.
4. Kukijar creates the club, the host's track and its roadmap. The host lands on the club page.

**Person joins**
1. They find the read on Reads, a topic or a shared link, and tap **Join this read**.
2. They answer the question, name their track, and send. The button shows **Requested**.
3. The host gets a notification, opens the club page and approves.
4. The person gets "You're in". Their track and roadmap are created. Open chapters can take kukis.
5. If they were a reader, they now have a pass and are on probation.

**Member posts**
1. A chapter opens. Members get a notification.
2. A member opens the chapter page and taps **Post a kuki to this chapter**.
3. The kuki goes to their track, and shows on the chapter page and in feeds.

**Pass holder becomes a member**
1. Members value their kukis. The probation checks pass.
2. They get the existing `probation_ended` notification and can post anywhere.
3. If the read ends first, the pass ends. They are a reader again, and their track stays.

**Leave, removal, end**
- Leave or removal: the track becomes normal, and its kukis leave the chapter pages.
- End early: all chapters open, requests close, passes end.

## 6. Tech stack

No new dependencies.

| Layer | Use |
|---|---|
| Go, `net/http` | New routes, Open Library call with `http.Client` and a timeout |
| templ | Pages and components |
| htmx | ISBN fill, approve and decline, join button state |
| Postgres, pgx, sqlc, goose | Tables and one migration |
| S3-compatible bucket, `media` | Covers |
| GitHub Actions `cron` workflow | Chapter-open notifications and pass ends |
| PostHog | Events in 4.5 |
| Vanilla JS | Chapter rows: add, delete, drag |
| Plain CSS | Drawn cover, chapter list, dark mode |
| Open Library API | Free book data, no key |

## 7. Implementation plan

Make one PR for each phase. Use rebase merge. Phases 3 to 5 wait for the designs they need.

**Phase 1: Clubs core** (`feat(clubs)`)
- Migration (4.1).
- Package `internal/feature/clubs`: `Start`, `Get`, chapters and schedule, `MayPost`.
- `posts` calls `MayPost`. The `CanPost` check moves into the service.
- `roadmaps` refuses edits on club tracks.
- Tests against Postgres:
  - host rules: not full member, trust below 0.8, one active read
  - cap is 30 or 50 from the host's trust at the start
  - open dates for both paces. Posting to a chapter that is not open is refused
  - a kuki on a club track without a chapter is refused
  - roadmap edits on a club track are refused

**Phase 2: Joining and the reader pass** (`feat(clubs)`)
- `Request`, `Approve`, `Decline`, `Leave`, `Remove`, `End`.
- `users`: pass holders in probation, `EndPass`.
- Notifications: `club_request`, `club_approved`, `club_removed`, `club_pass_ended`.
- Tests:
  - request after the last chapter opens is refused. A late member gets all open chapters
  - full club refuses approval. Pending requests do not count
  - decline wait of 7 days, and the block after 2 declines
  - a pass holder posts to their club track and nowhere else
  - one active pass for each reader
  - passing probation gives `can_post`. The pass ends at the read's end or on removal
  - leave or removal makes the roadmap the person's own, and the kukis leave the chapter page
  - ending early opens all chapters

**Phase 3: Pages** (`feat(clubs)`)
- Start a read, club page, join dialog, chapter page, composer changes.
- Host tools on the club page (after the design).
- Reads page and nav item (after the design).

**Phase 4: Daily job** (`feat(clubs)`)
- `OpenToday` in the daily cron: `chapter_open` and pass ends.
- Test: running twice on one day sends one notification.

**Phase 5: ISBN lookup** (`feat(clubs)`)
- `Lookup` against Open Library. The cover is copied into the bucket.
- ISBN field on Start a read (after the design).
- Tests with a fake Open Library server: full match, no table of contents, not found, timeout.

**Phase 6: Measures** (`feat(clubs)`)
- PostHog events in 4.5.
