# RFC 0001: Roadmaps on tracks

- Status: Implemented
- Date: 2026-12-09
- Design: "Kukijar — app design" canvas (https://claude.ai/artifact/V1GvCuPLpXZ8NqWhcZ48Ff). Artboards: Roadmap, Roadmap-Reader, Roadmap-Empty, RoadmapEdit-New, RoadmapEdit, RoadmapEdit-Delete, M-RoadmapEdit-Step, Post-Step, Compose-Step. Each has mobile and dark versions.

## 1. Project overview

A roadmap is a plan in a track. It is a list of steps. Each step tells what to learn and what to read.

The owner pastes the steps from a document or an AI chat. The owner checks a step when it is done. The owner attaches kukis to steps.

Readers see the plan, the progress, and the kukis for each step.

**Why:** Many people start a track with a plan. Now the plan is outside Kukijar. Readers cannot see it. A roadmap keeps the plan near the work.

**Limits:** A roadmap is not a course or a to-do app. It makes no notifications, no feed items and no badges.

| Word | Meaning |
|---|---|
| Roadmap | The plan of one track. A track has zero or one roadmap. |
| Step | One item in a roadmap. It has a title and text. |
| Current step | The first step that is not checked. |
| Faint step | A checked step that has no kuki. It shows dim. |

## 2. Core requirements

### Access
- Only the track owner can change a roadmap.
- Each track owner can make a roadmap. This includes users on probation.
- The track does not need a kuki first.
- All other users can only read the roadmap.

### Limits
- One roadmap for each track. It is optional.
- Maximum 30 steps.
- Step title: 1 to 80 characters. It is necessary.
- Step text: 0 to 2,000 visible characters. Link addresses do not count.
- A counter shows "N left" from 150 characters.
- You cannot save when a step is over the limit.

### Text format
- Step text keeps bold, italic, links and lists. Lists have one sub-level.
- When you paste, headings change to bold lines.
- Code, tables and quotes change to plain text.
- Images are removed.

### Kukis and steps
- A kuki has zero or one step.
- The step must be in the same track as the kuki.
- The owner can change the step in Edit cookie.
- Each step has a fixed ID. Checks and kuki links stay with the step when the order changes.

### Checks
- Only the owner can check a step.
- The owner can check steps in any order.
- The owner can remove a check.
- A check saves immediately.
- A check does not change the track status. The track status does not change checks.

### Delete
- When you delete a step, its kukis stay. They have no step after this.
- When you delete the roadmap, all kukis stay.
- Kukis keep their reactions and saves.
- When you delete a track, its roadmap is also deleted.

### Visibility
- The roadmap shows only on the Roadmap tab of the track page.
- The kuki page shows one line: "Roadmap › {step title}".
- Feed cards, profile cards, RSS, share cards and Explore do not show roadmap data.
- A check makes no notification and no feed item.
- The Roadmap tab uses the same `noindex` rule as the track page.
- Links in step text use the same sanitizer as kuki links.
- The kukis under a step use the same rules as the Kukis tab.

### Platforms
- Web only, desktop and mobile, light and dark.
- The API and the iOS app come later.

## 3. Core features

### 3.1 Roadmap tab, owner
- The track page has two tabs: Kukis and Roadmap.
- The tab shows "{done} of {total} steps done" and a progress bar.
- The steps show as a timeline. Each step has a checkbox, a title and a status line.
- The current step is open. The owner can open each step.
- An open step shows its text and "Kukis on this step".
- An open step has "Post a kuki to this step". This opens the composer with the step selected.
- The checkbox sends one htmx request. The list updates in place.
- A faint step has a dashed checkbox and the text "Checked, no kuki yet".
- Each step has an anchor, `#step-{n}`. The anchor opens the step.

### 3.2 Roadmap tab, reader
- The same view, but read-only.
- There is no "Edit roadmap" and no "Post a kuki to this step".
- If the track has no roadmap, the reader does not see the Roadmap tab.

### 3.3 No roadmap, owner
- The tab shows "Plan this track as steps" and a **Create roadmap** button.

### 3.4 Create and edit
- The editor is a separate page.
- Each step row has a drag handle, a title field, an open button and a delete button.
- The drag handle also moves the step with the arrow keys.
- An open step has a text box with Bold, Italic, Link and List.
- "Add step" adds a new step at the end.
- A new roadmap starts with two empty steps.
- The page saves all steps at one time.
- The save sends the version of the roadmap. If the version changed, the save stops. The page shows "This roadmap changed elsewhere. Reload to see it."
- If you leave with unsaved changes, the browser asks you to confirm.
- On save, empty steps are removed. A step with text must have a title.

### 3.5 Delete roadmap
- A dialog asks: "Delete this roadmap?"
- The dialog tells that the kukis stay.

### 3.6 Delete step
- A dialog asks: "Delete this step?"
- The step is removed from the form. The delete occurs when you save.

### 3.7 Step picker in the composer
- The picker is next to the track picker.
- It shows only when the track has a roadmap.
- The first option is "No step". Checked steps start with "✓".
- Default selection:

| Start | Selected step |
|---|---|
| Normal compose | The current step. "No step" if all steps are checked. |
| "Post a kuki to this step" | That step. |
| Draft | The step in the draft. The current step if that step is deleted. |

- A draft keeps its step.

### 3.8 Step picker in Edit cookie
- The same picker. It shows the step of the kuki.
- Use it to attach old kukis to steps, one at a time.

### 3.9 Step line on the kuki page
- The line shows under the track name.
- It links to `/@{handle}/{track}/roadmap#step-{n}`.
- If the kuki has no step, the line does not show.

### Not in this release
- API and iOS app.
- Bulk attach of old kukis. A later version can show a list "Kukis without a step".
- Reader progress and roadmap copies.
- A link between roadmap progress and track status.
- Roadmap data on cards, RSS, share cards, Explore or search.
- Notifications about roadmaps.
- Due dates, estimates, sub-steps and change history.

## 4. Core components

### 4.1 Data model

One new goose migration. It only adds tables and columns. It does not change existing data.

```sql
CREATE TABLE roadmaps (
    track_id   text PRIMARY KEY REFERENCES tracks (id) ON DELETE CASCADE,
    version    int NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE roadmap_steps (
    id         text PRIMARY KEY, -- ULID
    track_id   text NOT NULL REFERENCES roadmaps (track_id) ON DELETE CASCADE,
    position   int NOT NULL CHECK (position BETWEEN 1 AND 30),
    title      text NOT NULL CHECK (length(title) BETWEEN 1 AND 80),
    body_md    text NOT NULL DEFAULT '',
    checked_at timestamptz, -- NULL = not checked
    UNIQUE (track_id, position) DEFERRABLE INITIALLY DEFERRED
);

ALTER TABLE posts ADD COLUMN step_id text REFERENCES roadmap_steps (id) ON DELETE SET NULL;
CREATE INDEX posts_step ON posts (step_id) WHERE step_id IS NOT NULL;

ALTER TABLE roadmaps ENABLE ROW LEVEL SECURITY;
ALTER TABLE roadmap_steps ENABLE ROW LEVEL SECURITY;
```

- Drafts keep `step_id` in their JSON content.
- Go code checks that the step and the kuki are in the same track.
- The current step is calculated. It is not stored.
- Kuki soft delete is not in the schema yet. When it lands, its PR adds the deleted-kuki filter to the step queries: the kuki counts in `Get` and the kukis listed under each step.

### 4.2 Go packages
- New package `internal/feature/roadmaps`. It uses the same layout as `tracks`.
  - `Get`: the roadmap, its steps and the kuki count for each step.
  - `Save`: replaces the steps in one transaction. It returns `ErrConflict` if the version is old.
  - `Delete`, `SetChecked`, `Steps`.
- `posts`: writes `step_id` on create and edit.
- `drafts`: keeps `step_id`.
- Step text uses goldmark and bluemonday. The allowed tags are `strong`, `em`, `a`, `ul`, `ol`, `li`, `p` and `br`.

### 4.3 Web routes

| Route | Function |
|---|---|
| `GET /@{handle}/{track}/roadmap` | Roadmap tab |
| `POST /tracks/{id}/roadmap/steps/{step}/check` | Check or uncheck a step |
| `GET /tracks/{id}/roadmap/edit` | Editor |
| `POST /tracks/{id}/roadmap/edit` | Save |
| `GET /tracks/{id}/roadmap/delete` | Delete page, used without JS |
| `POST /tracks/{id}/roadmap/delete` | Delete the roadmap |
| `GET /write/steps?track={id}` | Step picker for another track, for htmx |
| `GET /write?track={id}&step={step}` | Composer with a step selected |

- templ components: `RoadmapTab`, `RoadmapSteps`, `RoadmapEmpty`, `RoadmapForm`, `StepPicker`, `StepLine`.
- JS file `roadmap-edit.js` does these tasks:
  - drag and arrow-key order
  - paste cleanup
  - counters
  - dialogs
  - the unsaved-changes warning
- Without JS, up and down buttons and a plain text area do the same work.

## 5. App and user flow

**Owner makes a plan**
1. Open the track. Select the Roadmap tab.
2. Select **Create roadmap**.
3. Type a title for each step. Paste the text.
4. Select **Create roadmap**. The Roadmap tab opens. Step 1 is current.

**Owner does the work**
1. Select **Post a kuki to this step**. Or select **Post**. The composer selects the current step.
2. Post the kuki. The kuki shows under the step.
3. Check the step when it is done. The next step becomes current.

**Owner corrects errors**
- Wrong step on a kuki: use Edit cookie.
- Plan changes: use Edit roadmap.
- Plan stops: delete the roadmap. The kukis stay.

**Reader**
1. Open a track. The Roadmap tab shows only if a roadmap exists.
2. Open a step. Read the plan and the kukis.
3. On a kuki page, select "Roadmap › {step}" to go to the step.

## 6. Tech stack

No new dependencies.

| Layer | Use |
|---|---|
| Go, `net/http` | New routes |
| templ | Pages and components |
| htmx | Check a step without a reload |
| Postgres, pgx, sqlc, goose | Tables and one migration |
| goldmark, bluemonday | Step text |
| Vanilla JS | Editor tasks |
| Plain CSS | Timeline, faint steps, dark mode |

## 7. Implementation plan

Make one PR for each phase. Use rebase merge.

1. **Schema and service.** Add the migration and the `roadmaps` package. Add tests for these items:
   - reorder keeps IDs, checks and kuki links
   - an old version gives a conflict
   - the limits
   - only the owner can write
   - delete keeps the kukis
2. **Read-only tab.** Add the tabs, the owner and reader views, the empty state and the anchors.
3. **Editor.** Add the form without JS first. Then add `roadmap-edit.js` and the delete dialogs.
4. **Checks.** Add the htmx check request.
5. **Kukis on steps.** Add `posts.step_id`, the pickers, the draft step and the kuki page line.
6. **Docs and tests.** Set this RFC to Implemented; it is the feature's doc. Do an accessibility test. Test in the browser on desktop and mobile, light and dark.
