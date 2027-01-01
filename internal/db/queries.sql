-- name: CountPeople :one
SELECT count(*) FROM people;

-- name: CreatePerson :one
-- The first Admin, with the setup token.
INSERT INTO people (email, password_hash, is_admin, keeps_password) VALUES ($1, $2, true, true) RETURNING *;

-- name: GetPersonByEmail :one
SELECT * FROM people WHERE email = $1;

-- CreateSession stores a login only while the person is as the sign-in found them: not disabled, and holding the
-- password it checked.
-- name: CreateSession :execrows
INSERT INTO sessions (token_hash, person_id, expires_at)
SELECT @token_hash, people.id, @expires_at FROM people
WHERE people.id = @person_id AND NOT people.disabled AND people.password_hash = @password_hash;

-- name: DropOldSessions :exec
-- The newest logins of the person stay, as many as keep.
DELETE FROM sessions WHERE sessions.person_id = @person_id AND sessions.token_hash NOT IN (
    SELECT s.token_hash FROM sessions s WHERE s.person_id = @person_id ORDER BY s.expires_at DESC LIMIT @keep);

-- name: GetSessionPerson :one
-- owns and trains say whether any Organization or Work Role is theirs to work in now: for an Admin, whether there is one.
-- belongs says whether they are in one.
SELECT sqlc.embed(people), sessions.view_as,
    CAST((people.is_admin AND EXISTS (SELECT 1 FROM organizations o WHERE o.retired_at IS NULL))
        OR EXISTS (SELECT 1 FROM organization_people m JOIN organizations o ON o.id = m.organization_id WHERE m.person_id = people.id AND m.owner AND o.retired_at IS NULL) AS boolean) AS owns,
    CAST((people.is_admin AND EXISTS (SELECT 1 FROM work_roles w JOIN organizations o ON o.id = w.organization_id WHERE o.retired_at IS NULL AND w.archived_at IS NULL))
        OR EXISTS (SELECT 1 FROM work_role_trainers t JOIN work_roles w ON w.id = t.work_role_id JOIN organizations o ON o.id = w.organization_id
            WHERE t.person_id = people.id AND o.retired_at IS NULL AND w.archived_at IS NULL) AS boolean) AS trains,
    CAST(EXISTS (SELECT 1 FROM organization_people m JOIN organizations o ON o.id = m.organization_id WHERE m.person_id = people.id AND o.retired_at IS NULL) AS boolean) AS belongs
FROM sessions JOIN people ON people.id = sessions.person_id
WHERE sessions.token_hash = @token_hash AND sessions.expires_at > @now AND NOT people.disabled
    -- An account of another LMS is signed in only by a launch from there.
    AND (people.lms_id IS NULL OR EXISTS (SELECT 1 FROM lms_sessions s JOIN lms ON lms.id = s.lms_id WHERE s.login = sessions.token_hash AND lms.enabled));

-- name: SignedInFrom :one
-- When a person last signed in from place.
SELECT at FROM sign_in_places WHERE person_id = $1 AND place = $2;

-- name: KeepSignInPlace :exec
INSERT INTO sign_in_places (person_id, place, at) VALUES ($1, $2, $3) ON CONFLICT (person_id, place) DO UPDATE SET at = excluded.at;

-- name: ForgetSignInPlaces :exec
DELETE FROM sign_in_places WHERE at < @before;

-- name: ForgetSessions :exec
DELETE FROM sessions WHERE expires_at < @before;

-- name: ForgetKeys :exec
DELETE FROM api_keys WHERE expires_at < @before;

-- name: SetViewAs :exec
UPDATE sessions SET view_as = @view_as WHERE token_hash = @token_hash;

-- EndSession deletes one login and names whose it was; no row when it was already gone.
-- name: EndSession :one
DELETE FROM sessions WHERE token_hash = $1
RETURNING CAST((SELECT people.email FROM people WHERE people.id = sessions.person_id) AS text) AS email;

-- name: GetLudusConnection :one
SELECT * FROM ludus_connection;

-- name: LudusServer :one
SELECT server FROM ludus_connection;

-- name: SaveLudusConnection :one
UPDATE ludus_connection SET url = $1, api_key = $2, trusted = $3, seen = $3 RETURNING *;

-- name: SaveLudusCertificate :exec
UPDATE ludus_connection SET trusted = $1, seen = $2;

-- name: SetLudusEndpoint :exec
UPDATE ludus_connection SET endpoint = $1;

-- name: SetLudusServer :exec
UPDATE ludus_connection SET server = $1, server_url = $2;

-- name: CountInLudus :one
-- The Ranges Guildhall made in Ludus, or may have, and the Attempts on them not graded yet; a row goes when its Range is gone.
SELECT count(*) AS ranges, (SELECT count(*) FROM attempts WHERE graded_at IS NULL AND range_id IN
    (SELECT id FROM ranges WHERE created OR create_attempted_at IS NOT NULL)) AS attempts
FROM ranges WHERE created OR create_attempted_at IS NOT NULL;

-- name: DropRangesInLudus :many
DELETE FROM ranges WHERE created OR create_attempted_at IS NOT NULL RETURNING *;

-- What Guildhall knew of a Ludus server it no longer works with, where it has no Range: ForgetLudusServer in tx.go.
-- name: forgetEndpoint :exec
-- The WireGuard address stays only when the new one is at the same address.
UPDATE ludus_connection SET endpoint = '' WHERE server_url <> @address;

-- name: forgetBindings :exec
INSERT INTO ludus_unbound (person_id, at) SELECT id, CAST(@at AS timestamptz) FROM people WHERE true ON CONFLICT (person_id) DO UPDATE SET at = EXCLUDED.at;

-- name: forgetKeysShown :exec
DELETE FROM ludus_keys_shown;

-- name: forgetReceipts :exec
DELETE FROM collection_receipts;

-- name: forgetOutside :exec
DELETE FROM outside_ranges;

-- name: forgetInstalled :exec
UPDATE dependencies SET installed_at = NULL, installed_unsure = false, lent_over = NULL, problem = '';

-- name: forgetUsers :exec
UPDATE people SET ludus_user_id = NULL, ludus_user_linked = false, ludus_user_marker = '', ludus_user_attempted_at = NULL;

-- name: InsertBlueprint :one
INSERT INTO blueprints (slug, digest, version, name, description, tags, range_config, requirements, workstation, submitted_by, banner)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING id;

-- name: AddDependency :one
-- No row when it is known already.
INSERT INTO dependencies (kind, name, version, origin, digest)
VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING RETURNING id;

-- name: SaveArchive :exec
-- A folder role's content never changes for one digest, so the first copy stays.
INSERT INTO dependency_archives (dependency_id, archive) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: GetArchive :one
SELECT archive FROM dependency_archives WHERE dependency_id = $1;

-- name: LinkDependency :exec
INSERT INTO blueprint_dependencies (blueprint_id, dependency_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: GetBlueprintBanner :one
SELECT banner, status FROM blueprints WHERE id = $1;

-- name: ListBlueprints :many
SELECT * FROM blueprints ORDER BY name, created_at;

-- name: ListBlueprintDependencies :many
SELECT bd.blueprint_id, d.* FROM blueprint_dependencies bd JOIN dependencies d ON d.id = bd.dependency_id
ORDER BY d.kind, d.name;

-- name: GetPerson :one
SELECT * FROM people WHERE id = $1;

-- name: SetLudusUserMarker :execrows
UPDATE people SET ludus_user_marker = $2 WHERE id = $1 AND ludus_user_id IS NULL;

-- name: MarkLudusUserAttempt :execrows
-- The create of the person's Ludus user may go to Ludus now; without a time, Ludus refused it.
UPDATE people SET ludus_user_attempted_at = @at WHERE id = @id AND ludus_user_id IS NULL;

-- name: SetLudusUserID :execrows
UPDATE people SET ludus_user_id = $2 WHERE id = $1 AND ludus_user_id IS NULL;

-- name: SetKeyShown :exec
-- Before a Ludus user's key is shown: it counts while the person holds that Ludus user.
INSERT INTO ludus_keys_shown (person_id, ludus_user_id) VALUES ($1, $2)
ON CONFLICT (person_id) DO UPDATE SET ludus_user_id = EXCLUDED.ludus_user_id, ended = false;

-- name: KeysToEnd :many
-- Who holds a key to their Ludus user and may no longer (mayHoldKey).
SELECT p.id FROM ludus_keys_shown k JOIN people p ON p.id = k.person_id AND p.ludus_user_id = k.ludus_user_id
WHERE NOT k.ended AND (p.disabled OR p.deleting OR NOT (p.is_admin OR (p.is_instructor AND (SELECT instructor_keys FROM settings)))) ORDER BY p.id;

-- name: SetKeyEnded :exec
-- The row stays: what was done with the key does not end with it, so KeyShown goes on.
UPDATE ludus_keys_shown SET ended = true WHERE person_id = $1;

-- name: KeyShown :one
-- Whether a key to the Ludus user the person holds now was shown.
SELECT EXISTS (SELECT 1 FROM ludus_keys_shown k JOIN people p ON p.id = k.person_id
    WHERE k.person_id = $1 AND k.ludus_user_id = p.ludus_user_id);

-- name: HoldsExamRange :one
-- Whether the person holds a Range launched for an Exam, in any state until it is gone.
SELECT EXISTS (SELECT 1 FROM ranges WHERE person_id = $1 AND exam);

-- name: GetBlueprint :one
SELECT * FROM blueprints WHERE id = $1;

-- name: SetTestDrift :exec
-- What this Range, a Range design's test run still going, found Ludus holding at another version than pinned.
UPDATE test_runs SET drift = $2 WHERE range_id = $1 AND unit = '' AND state = 'launching';

-- name: BlueprintGalaxyPins :many
-- The pinned galaxy roles and collections of a Blueprint.
SELECT d.kind, d.name, d.version FROM blueprint_dependencies bd JOIN dependencies d ON d.id = bd.dependency_id
WHERE bd.blueprint_id = $1 AND d.origin = 'galaxy' AND d.version <> '' AND d.kind IN ('role', 'collection')
ORDER BY d.kind, d.name;

-- name: EndTestDeploy :exec
-- Ends the Range design's test run this Range is, if it is still going; any other Range changes nothing.
UPDATE test_runs SET state = $2, problem = $3 WHERE range_id = $1 AND unit = '' AND state = 'launching';

-- name: CreateRange :one
INSERT INTO ranges (ludus_range_id, person_id, blueprint_id, workstation, ends_at, course, unit, grader, state, ludus_marker, exam, course_id, sitting, test_run, test_of, look_until, steps)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17) RETURNING *;

-- name: CountTestRanges :one
SELECT count(*) FROM ranges WHERE person_id = $1 AND test_of <> 0;

-- name: EndLook :exec
-- The test this Range is for has ended, so it goes at @until, or earlier when it was to go before.
UPDATE ranges SET look_until = @until WHERE id = @id AND look_until > @until;

-- name: AnyLook :one
SELECT CAST(EXISTS (SELECT 1 FROM ranges WHERE look_until > $1) AS boolean) AS any_look;

-- name: EndLooks :exec
-- So have the tests of a release that is no longer to be tested, and those a newer test of the same Range Unit by the
-- same person follows: nobody ends a colleague's.
UPDATE ranges SET look_until = @until WHERE look_until > @until AND (NOT EXISTS (SELECT 1 FROM releases r WHERE r.id = ranges.test_of AND r.state IN ('testing', 'review'))
    OR EXISTS (SELECT 1 FROM test_runs t JOIN test_runs n ON n.release_id = t.release_id AND n.unit = t.unit AND n.person = t.person AND n.id > t.id WHERE t.range_id = ranges.id));

-- name: KeepReceipt :execrows
-- A look at a person's own copy of a collection, kept only while they still hold that Ludus user, and only over an
-- earlier look: one that finishes late never replaces a newer one. It never waits on Ludus: the read is done before.
INSERT INTO collection_receipts (person_id, name, ludus_user_id, state, version, expected, checked_at)
SELECT p.id, @name, @ludus_user_id, @state, @version, @expected, @checked_at FROM people p
WHERE p.id = @person_id AND p.ludus_user_id = @ludus_user_id
    AND NOT EXISTS (SELECT 1 FROM ludus_unbound u WHERE u.person_id = p.id AND u.at >= @checked_at)
ON CONFLICT (person_id, name) DO UPDATE SET ludus_user_id = EXCLUDED.ludus_user_id, state = EXCLUDED.state,
    version = EXCLUDED.version, expected = EXCLUDED.expected, checked_at = EXCLUDED.checked_at
WHERE collection_receipts.ludus_user_id <> EXCLUDED.ludus_user_id OR collection_receipts.checked_at <= EXCLUDED.checked_at;

-- name: ListReceipts :many
-- Each person's receipts of the Ludus user they hold now.
SELECT r.* FROM collection_receipts r JOIN people p ON p.id = r.person_id AND p.ludus_user_id = r.ludus_user_id
ORDER BY r.person_id, r.name;

-- name: HoldsUnitRange :one
-- Whether the person holds a Range of this Range Unit, in any state until it is gone.
SELECT EXISTS (SELECT 1 FROM ranges WHERE ranges.person_id = $1 AND course = $2 AND unit = $3 AND NOT EXISTS (SELECT 1 FROM simulation_seats z WHERE z.range_id=ranges.id));

-- name: GetRange :one
SELECT * FROM ranges WHERE id = $1;

-- name: ListRanges :many
-- The Ranges of some people (db.Who).
SELECT r.*, CAST(coalesce((SELECT ss.simulation_id FROM simulation_seats ss WHERE ss.range_id=r.id),0) AS bigint) AS simulation, b.name AS blueprint_name, b.version AS blueprint_version, p.email AS owner_email, COALESCE(c.title, '') AS course_title, COALESCE(c.units, '[]') AS course_units, COALESCE(t.launch_usual, 0) AS usual
FROM ranges r JOIN blueprints b ON b.id = r.blueprint_id JOIN people p ON p.id = r.person_id LEFT JOIN courses c ON c.id = r.course_id
LEFT JOIN blueprint_settings t ON t.slug = b.slug
WHERE r.person_id BETWEEN CAST(@from_person AS bigint) AND CAST(@to_person AS bigint)
AND (@from_person <> @to_person OR NOT EXISTS (SELECT 1 FROM simulation_seats z JOIN simulations s ON s.id=z.simulation_id WHERE z.range_id=r.id AND (s.state <> 'live' OR z.access <> 'open')))
ORDER BY r.created_at, r.id;

-- name: ReachedRanges :many
-- The Ranges an Instructor looks after though they are another's: those launched for what an Assignment gives their holder
-- that the Instructor made, or that names a Class the Instructor teaches, and, of whoever learns in such a Class, those that
-- no Assignment asks for. One that only another's Assignment asks for is not theirs: anyone can be put in a Class, so
-- being in it opens nothing of what others gave the person. Of a colleague, who is staff, only those launched since for
-- such an Assignment: whatever else a colleague launches is their own work. An Exam's Range is of its own sitting alone.
-- Never a test's: that is the Forge's. Nor a Simulation seat's, whoever adds its participant to a Class: SeatRanges.
WITH reach AS (
    SELECT ap.person_id, ap.assignment_id, CAST(0 AS bigint) AS class_id FROM assignment_people ap
    UNION ALL SELECT cp.person_id, ac.assignment_id, ac.class_id FROM assignment_classes ac JOIN class_people cp ON cp.class_id = ac.class_id
), asked AS (
    -- What asks for each Range: whether the Instructor made the Assignment or teaches the Class through which it reaches the
    -- person, and whether the Range came after it.
    SELECT r.id AS range_id, r.created_at >= a.created_at AS since,
        a.created_by = CAST(@instructor_email AS text)
            OR EXISTS (SELECT 1 FROM class_instructors ci WHERE ci.class_id = x.class_id AND ci.person_id = CAST(@instructor_id AS bigint)) AS theirs
    FROM ranges r JOIN blueprints b ON b.id = r.blueprint_id JOIN reach x ON x.person_id = r.person_id JOIN assignments a ON a.id = x.assignment_id
    WHERE (CAST(sqlc.narg(only_range) AS bigint) IS NULL OR r.id = sqlc.narg(only_range))
        AND (a.kind = 'course' AND a.slug = r.course AND (NOT r.exam OR r.sitting = a.id)
            OR a.kind = 'blueprint' AND r.course = '' AND a.slug = b.slug AND r.created_at >= a.created_at
            OR a.kind = 'campaign' AND EXISTS (SELECT 1 FROM campaign_courses s WHERE s.assignment_id = a.id AND s.slug = r.course))
)
SELECT r.id FROM ranges r JOIN people p ON p.id = r.person_id
WHERE r.test_of = 0 AND r.test_run = 0
    AND (CAST(sqlc.narg(only_range) AS bigint) IS NULL OR r.id = sqlc.narg(only_range))
    AND NOT EXISTS (SELECT 1 FROM simulation_seats z WHERE z.range_id = r.id) AND (
        EXISTS (SELECT 1 FROM asked k WHERE k.range_id = r.id AND k.theirs AND (k.since OR NOT (p.is_admin OR p.is_instructor OR p.is_author)))
        OR NOT (p.is_admin OR p.is_instructor OR p.is_author) AND NOT r.exam
            AND EXISTS (SELECT 1 FROM class_people cp JOIN class_instructors ci ON ci.class_id = cp.class_id WHERE cp.person_id = p.id AND ci.person_id = @instructor_id)
            AND NOT EXISTS (SELECT 1 FROM asked k WHERE k.range_id = r.id))
ORDER BY r.id;

-- name: UsedRangeNumbers :many
SELECT number FROM ranges WHERE number IS NOT NULL;

-- name: SetRangeNumber :exec
UPDATE ranges SET number = $2 WHERE id = $1 AND state = 'launching';

-- name: MarkCreateAttempt :execrows
-- The create may go to Ludus now. None goes for a Range that is no longer launching, nor while Ludus holds another
-- version of a role or collection of its design for a test run, or not the one approved: from here to the end of the
-- deploy no other takes its place (NameInUse).
UPDATE ranges SET create_attempted_at = @at WHERE ranges.id = @id AND state = 'launching' AND NOT EXISTS (
    SELECT 1 FROM blueprint_dependencies bd JOIN dependencies d ON d.id = bd.dependency_id JOIN dependencies o ON o.kind = d.kind AND o.name = d.name
    WHERE bd.blueprint_id = ranges.blueprint_id AND d.kind <> 'template'
      AND (o.id <> d.id AND o.lent_over IS NOT NULL OR o.id = d.id AND d.installed_at IS NULL AND d.status = 'approved'));

-- name: ClearCreateAttempt :exec
-- Ludus refused the create, or it was never sent.
UPDATE ranges SET create_attempted_at = NULL WHERE id = $1;

-- name: MarkDeployAttempt :execrows
UPDATE ranges SET deploy_attempted_at = @at WHERE id = @id AND state = 'launching';

-- name: SetRangeCreated :exec
UPDATE ranges SET created = true WHERE id = $1;

-- name: MoveRange :execrows
-- Only from the state the worker read: a Destroy that landed while Ludus was asked wins.
UPDATE ranges SET state = @state, error = @error, state_since = CASE WHEN state = @state THEN state_since ELSE now() END WHERE id = @id AND state = @was;

-- name: SetRangeStep :exec
-- A launch only goes on, and only while Ludus deploys it.
UPDATE ranges SET step = @step WHERE id = @id AND state = 'deploying' AND step < @step;

-- name: SetRangeWhy :exec
UPDATE ranges SET step = @step, why = @why WHERE id = @id;

-- name: GetLaunchTimes :one
SELECT launch_times FROM blueprint_settings WHERE slug = $1;

-- name: ListLaunchTimes :many
SELECT slug, launch_usual FROM blueprint_settings WHERE launch_usual > 0;

-- name: SetLaunchTimes :exec
INSERT INTO blueprint_settings (slug, launch_times, launch_usual) VALUES ($1, $2, $3)
ON CONFLICT (slug) DO UPDATE SET launch_times = excluded.launch_times, launch_usual = excluded.launch_usual;

-- name: StartReset :execrows
-- Only a deployed Range resets, so a second Reset while one runs is refused, and never under a Submit being graded.
UPDATE ranges SET state = 'resetting', state_since = now()
WHERE ranges.id = $1 AND state = 'deployed' AND NOT EXISTS (SELECT 1 FROM attempts WHERE attempts.range_id = $1 AND graded_at IS NULL);

-- name: StartDestroy :exec
-- A Range already being destroyed keeps the cause its destroy started with.
UPDATE ranges SET state = 'destroying', state_since = CASE WHEN state = 'destroying' THEN state_since ELSE now() END,
    destroy_reason = CASE WHEN state = 'destroying' THEN destroy_reason ELSE CAST(@reason AS text) END,
    destroy_correlation = CASE WHEN state = 'destroying' THEN destroy_correlation ELSE CAST(@correlation AS text) END
WHERE id = @id;

-- name: SetDestroySent :execrows
UPDATE ranges SET destroy_sent_at = @now WHERE id = @id;

-- name: DeleteRange :one
DELETE FROM ranges WHERE id = $1 RETURNING *;

-- name: ApproveBlueprint :exec
UPDATE blueprints SET status = 'approved', rank = $2, approved_at = now() WHERE id = $1;

-- name: ReplaceLiveBlueprints :many
-- An approved newer version replaces the older ones in the Catalog; never the reverse.
UPDATE blueprints SET status = 'replaced' WHERE slug = $1 AND id < $2 AND status = 'approved' RETURNING id, version;

-- name: RetireBlueprint :execrows
UPDATE blueprints SET status = 'retired' WHERE id = $1 AND status = 'approved';

-- name: GetDependency :one
SELECT * FROM dependencies WHERE id = $1;

-- name: ApproveDependency :exec
-- A version older than one of its name installed since is history at once: Guildhall never installs it, and its
-- Blueprints run the installed copy, as for a replaced one. So is a template copy Submit found on Ludus once Guildhall has
-- installed a folder version of its name, whatever their order: Ludus holds Guildhall's copy under the name. Such a copy
-- is never a newer version of the name, so it never makes a folder version history. Nor does one there for a test run.
UPDATE dependencies AS d SET approved_at = now(), status = CASE WHEN EXISTS (
    SELECT 1 FROM dependencies o WHERE o.kind = d.kind AND o.name = d.name
      AND (o.kind <> 'template' OR o.origin = 'folder')
      AND (o.id > d.id OR (d.kind = 'template' AND d.origin <> 'folder'))
      AND (o.installed_at IS NOT NULL AND o.lent_over IS NULL OR o.installed_unsure OR o.status = 'replaced'
        OR EXISTS (SELECT 1 FROM dependencies l WHERE l.lent_over = o.id))) THEN 'replaced' ELSE 'approved' END
WHERE d.id = $1 AND d.status <> 'approved';

-- name: InstallDependency :exec
-- Guildhall installed this version on the Ludus server; Guildhall's own grader is approved by installing it.
-- Written after the Ludus call: what ran meanwhile ran the copy there before.
UPDATE dependencies SET status = 'approved', approved_at = coalesce(approved_at, now()), installed_at = now(), installed_unsure = false, lent_over = NULL, problem = '' WHERE id = $1;

-- name: SetInstallUnsure :exec
-- True before a template is uploaded: until Ludus answers, Guildhall cannot say whether it holds this version.
UPDATE dependencies SET installed_unsure = $2 WHERE id = $1;

-- name: UninstallName :exec
-- Ludus no longer holds any copy of this name, as when a template was deleted to be replaced: the version it held is
-- replaced from then on, and removed_at marks it the copy a failed replacement may restore. Any earlier removal is no
-- longer what Ludus held, so its marker goes in the same statement. An approved template copy Submit found on Ludus
-- is replaced too, as Ludus no longer holds it; only a folder version has an archive to restore.
UPDATE dependencies SET status = CASE WHEN installed_at IS NOT NULL OR installed_unsure OR (origin <> 'folder' AND status = 'approved')
        THEN 'replaced' ELSE status END,
    removed_at = CASE WHEN (installed_at IS NOT NULL OR installed_unsure) AND origin = 'folder' THEN now() END,
    installed_at = NULL, installed_unsure = false
WHERE kind = $1 AND name = $2;

-- name: ReplaceOtherVersions :exec
-- Ludus holds one copy per name, so installing this version replaces the one installed before. An approved version
-- never installed stays approved and not installed when it is newer; an older one is history from then on,
-- and its Blueprints run this version. So is an approved template copy Submit found on Ludus, whatever its ID: Ludus
-- holds this version under the name from then on. A newer one that was there for a test run only is no history yet.
UPDATE dependencies SET status = CASE WHEN lent_over IS NOT NULL AND id > $3 THEN status ELSE 'replaced' END,
    installed_at = NULL, installed_unsure = false, lent_over = NULL, problem = '' WHERE kind = $1 AND name = $2 AND id <> $3
  AND (installed_at IS NOT NULL OR installed_unsure OR lent_over IS NOT NULL OR (id < $3 AND status = 'approved')
    OR (kind = 'template' AND origin <> 'folder' AND status = 'approved'));

-- name: OnLudus :one
-- The version of a role or collection Ludus holds, or may hold while a test run's is brought or the one before goes back.
SELECT * FROM dependencies WHERE kind = $1 AND name = $2 AND (installed_at IS NOT NULL OR lent_over IS NOT NULL);

-- name: NameInUse :one
-- Whether a deploy that may be running reads another version of this role or collection than @but; with @tests only
-- those of test runs. It began with MarkCreateAttempt.
SELECT CAST(EXISTS (SELECT 1 FROM ranges r JOIN blueprint_dependencies l ON l.blueprint_id = r.blueprint_id JOIN dependencies d ON d.id = l.dependency_id
    WHERE d.kind = @kind AND d.name = @name AND r.state IN ('launching', 'deploying') AND r.create_attempted_at IS NOT NULL
      AND (r.test_of <> 0 OR NOT CAST(@tests AS boolean))
      AND NOT EXISTS (SELECT 1 FROM blueprint_dependencies m WHERE m.blueprint_id = r.blueprint_id AND m.dependency_id = @but)) AS boolean) AS in_use;

-- name: EndLoan :exec
-- No version of this role or collection is known to be on Ludus until the next call says so.
UPDATE dependencies SET lent_over = NULL, installed_at = NULL, problem = '' WHERE kind = $1 AND name = $2 AND (lent_over IS NOT NULL OR installed_at IS NOT NULL);

-- name: Lend :exec
-- Written before Ludus is asked, so that whatever comes of it, what Ludus held before is known, and goes back.
UPDATE dependencies SET lent_over = $2 WHERE id = $1;

-- name: Lent :exec
UPDATE dependencies SET installed_at = now() WHERE id = $1;

-- name: GiveBack :exec
-- The version before may be on Ludus again or not until its install is done.
UPDATE dependencies SET installed_at = NULL, problem = $2 WHERE id = $1;

-- name: LentDependencies :many
SELECT * FROM dependencies WHERE lent_over IS NOT NULL ORDER BY id;

-- name: DesignWaits :many
-- The roles and collections of a design of which Ludus holds another version for a test run, or for whose return it waits.
SELECT DISTINCT d.kind, d.name FROM blueprint_dependencies bd JOIN dependencies d ON d.id = bd.dependency_id JOIN dependencies o ON o.kind = d.kind AND o.name = d.name
WHERE bd.blueprint_id = $1 AND o.lent_over <> 0 AND (o.id <> d.id OR o.installed_at IS NULL) ORDER BY d.kind, d.name;

-- name: ListDependencies :many
SELECT * FROM dependencies ORDER BY kind, name, created_at;

-- name: GetSettings :one
SELECT * FROM settings;

-- name: SetSecondPerson :exec
UPDATE settings SET second_person = $1;

-- name: SetWatchersShown :execrows
UPDATE settings SET watchers_shown = $1 WHERE watchers_shown <> $1;

-- name: SetSettings :exec
UPDATE settings SET range_limit = $1, server_budget_gb = $2, max_deploys = $3, range_lifetime_hours = $4, range_extension = $5,
    range_limit_on = $6, server_budget_on = $7, max_deploys_on = $8, range_lifetime_on = $9, track_outside_ranges = $10, second_person = $11, forge_limit_gb = $12, forge_limit_on = $13, instructor_keys = $14;

-- name: ListRangeUse :many
-- Every Range counts until it is destroyed, whatever its state; a queued one toward its owner's Range Limit only.
SELECT r.person_id, r.state, b.name, b.range_config FROM ranges r JOIN blueprints b ON b.id = r.blueprint_id ORDER BY r.id;

-- name: ListQueue :many
-- The Launch Queue: Ranges waiting to start, in the order Launch was pressed.
SELECT r.id, b.range_config FROM ranges r JOIN blueprints b ON b.id = r.blueprint_id WHERE r.state = 'queued' ORDER BY r.id;

-- name: CountStarting :one
-- Ranges let out of the Launch Queue and not yet deployed: each holds a deploy slot.
SELECT count(*) FROM ranges WHERE state IN ('launching', 'deploying');

-- name: AdmitRange :exec
-- A Range leaves the Launch Queue; its Range Lifetime starts now, not when Launch was pressed.
UPDATE ranges SET state = 'launching', state_since = now(), ends_at = $2, error = '' WHERE id = $1 AND state = 'queued';

-- name: ExtendRange :execrows
-- To ends_at: the first time whenever its owner likes, and again once it ends by @again.
UPDATE ranges SET ends_at = @ends_at, extended = true
WHERE id = @id AND (NOT extended OR ends_at <= @again) AND state NOT IN ('destroying', 'queued');

-- name: EndRanges :many
-- Marks for destroy every Range whose Range Lifetime ended by now, while Range Lifetime is on, and every test's Range
-- whose time is up, with the sweep's correlation as its cause. A Range already being destroyed keeps its own, and one a Submit still waits to be graded on
-- is left until it is, or is given back (GiveBackAttempts).
UPDATE ranges SET state = 'destroying', state_since = now(), destroy_reason = CASE WHEN look_until <= @now THEN 'test_ended' ELSE 'lifetime' END, destroy_correlation = CAST(@correlation AS text)
WHERE state <> 'destroying' AND (look_until <= @now OR ends_at <= @now AND state <> 'queued' AND (SELECT range_lifetime_on FROM settings))
    AND NOT EXISTS (SELECT 1 FROM attempts WHERE attempts.range_id = ranges.id AND graded_at IS NULL)
RETURNING id, ludus_range_id, number, person_id, destroy_reason;

-- name: GiveBackAttempts :many
-- Gives back every Submit outside an Exam still not graded that was made before @before: it does not count.
UPDATE attempts SET graded_at = now(), note = @note, given_back = true
WHERE graded_at IS NULL AND assignment_id IS NULL AND coalesce(logs_until, created_at) < CAST(@before AS timestamptz)
RETURNING id, person_id, course, unit;

-- name: AnyLifetimeEnded :one
-- Whether EndRanges would mark any, or GiveBackAttempts give any back.
SELECT CAST(EXISTS (SELECT 1 FROM ranges WHERE state <> 'destroying' AND (look_until <= @now OR ends_at <= @now AND state <> 'queued' AND (SELECT range_lifetime_on FROM settings))
        AND NOT EXISTS (SELECT 1 FROM attempts WHERE attempts.range_id = ranges.id AND graded_at IS NULL))
    OR EXISTS (SELECT 1 FROM attempts WHERE graded_at IS NULL AND assignment_id IS NULL AND coalesce(logs_until, created_at) < CAST(@before AS timestamptz)) AS boolean) AS any_ended;

-- name: RestartLifetimes :exec
-- Range Lifetime was just turned on: every Range starts a full lifetime, ending at $1.
UPDATE ranges SET ends_at = $1, extended = false WHERE state <> 'destroying';

-- name: LudusRangeIDs :many
SELECT ludus_range_id FROM ranges;

-- name: UpsertOutsideRange :exec
INSERT INTO outside_ranges (ludus_range_id, ludus_user_id, number, state, ram_gb) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (ludus_range_id) DO UPDATE SET ludus_user_id = excluded.ludus_user_id, number = excluded.number,
    state = excluded.state, ram_gb = excluded.ram_gb;

-- name: PruneOutsideRanges :exec
-- Drops the Ranges the last look at Ludus did not find (seen is an In list); all of them when nothing was seen.
DELETE FROM outside_ranges WHERE strpos(@seen, '//' || ludus_range_id || '//') = 0;

-- name: ListOutsideRanges :many
-- Each with the person whose Ludus user holds it; none for a Range with no owner.
SELECT o.*, p.id AS person_id, CAST(coalesce(p.email, '') AS text) AS owner_email
FROM outside_ranges o LEFT JOIN people p ON p.ludus_user_id = o.ludus_user_id
ORDER BY o.number;

-- name: TrackingOutside :one
-- Whether an Admin tracks the Ranges made outside Guildhall.
SELECT track_outside_ranges FROM settings;

-- name: OutsideRAM :one
SELECT CAST(coalesce(sum(ram_gb), 0) AS double precision) FROM outside_ranges;

-- name: BlueprintCollections :many
SELECT d.name FROM blueprint_dependencies bd JOIN dependencies d ON d.id = bd.dependency_id
WHERE bd.blueprint_id = $1 AND d.kind = 'collection';

-- name: BlueprintNotInstalled :many
-- The approved roles, collections, and folder templates of a Blueprint Guildhall has not installed on the Ludus server,
-- and its templates replaced while no version of the name is installed, as after a failed replacement. A built-in
-- template is on the server already. A replaced template copy Submit found on Ludus counts as no installed copy, even
-- with installed_at set, as an upgrade may have left it. One that only makes room for a
-- test run is not missing (DesignWaits); one whose name a test run brought to Ludus, where Guildhall had installed none, is.
SELECT d.kind, d.name FROM blueprint_dependencies bd JOIN dependencies d ON d.id = bd.dependency_id
WHERE bd.blueprint_id = $1 AND (
    (d.installed_at IS NULL AND d.status = 'approved' AND (d.kind <> 'template' OR d.origin = 'folder')
        AND NOT EXISTS (SELECT 1 FROM dependencies l WHERE l.lent_over = d.id))
    OR EXISTS (SELECT 1 FROM dependencies l WHERE l.kind = d.kind AND l.name = d.name AND l.id <> d.id AND l.lent_over = 0)
    OR (d.status = 'replaced' AND d.kind = 'template' AND (d.installed_at IS NULL OR d.origin <> 'folder')
        AND NOT EXISTS (SELECT 1 FROM dependencies i WHERE i.kind = d.kind AND i.name = d.name AND i.installed_at IS NOT NULL
          AND (i.origin = 'folder' OR i.status <> 'replaced'))))
ORDER BY d.kind, d.name;

-- name: BlueprintInstalledContent :many
-- The roles and collections of a Blueprint of which Guildhall installed a version: Ludus must still hold the name.
SELECT DISTINCT d.kind, d.name FROM blueprint_dependencies bd JOIN dependencies d ON d.id = bd.dependency_id
WHERE bd.blueprint_id = $1 AND d.kind IN ('role', 'collection')
  AND EXISTS (SELECT 1 FROM dependencies i WHERE i.kind = d.kind AND i.name = d.name AND i.installed_at IS NOT NULL)
ORDER BY d.kind, d.name;

-- name: BlueprintRoles :many
SELECT d.name FROM blueprint_dependencies bd JOIN dependencies d ON d.id = bd.dependency_id
WHERE bd.blueprint_id = $1 AND d.kind = 'role';

-- name: ListPeople :many
SELECT * FROM people ORDER BY email;

-- name: InvitePerson :one
-- A new person, or a re-invite of someone whose invite is still open (no password set, no OIDC sign-in): they stay the
-- invite of whoever made the first, while that person may still invite.
INSERT INTO people (email, password_hash, invite_hash, invite_expires_at, invited_by) VALUES ($1, '', $2, $3, $4)
ON CONFLICT (email) DO UPDATE SET invite_hash = excluded.invite_hash, invite_expires_at = excluded.invite_expires_at,
    invited_by = CASE WHEN EXISTS (SELECT 1 FROM people i WHERE i.id = people.invited_by AND NOT i.disabled AND NOT i.deleting AND (i.is_admin OR i.is_instructor
            OR EXISTS (SELECT 1 FROM organization_people m JOIN organizations o ON o.id = m.organization_id WHERE m.person_id = i.id AND m.owner AND o.retired_at IS NULL)))
        THEN people.invited_by ELSE excluded.invited_by END
WHERE people.invite_hash IS NOT NULL
RETURNING *;

-- name: MayStillInvite :one
-- Whether person id may invite people: only then do the links they made work.
SELECT EXISTS (SELECT 1 FROM people i WHERE i.id = CAST(@id AS bigint) AND NOT i.disabled AND NOT i.deleting AND (i.is_admin OR i.is_instructor
            OR EXISTS (SELECT 1 FROM organization_people m JOIN organizations o ON o.id = m.organization_id WHERE m.person_id = i.id AND m.owner AND o.retired_at IS NULL)));

-- name: InviteOpen :one
-- An invite holds while who made it may still invite.
SELECT EXISTS (SELECT 1 FROM people p JOIN people i ON i.id = p.invited_by AND NOT i.disabled AND NOT i.deleting AND (i.is_admin OR i.is_instructor
            OR EXISTS (SELECT 1 FROM organization_people m JOIN organizations o ON o.id = m.organization_id WHERE m.person_id = i.id AND m.owner AND o.retired_at IS NULL))
    WHERE p.invite_hash = @invite_hash AND p.invite_expires_at > @now AND NOT p.disabled);

-- name: ResetOpen :one
SELECT EXISTS (SELECT 1 FROM people WHERE reset_hash = @reset_hash AND reset_expires_at > @now AND NOT disabled AND NOT deleting);

-- name: AcceptInvite :one
UPDATE people SET password_hash = @password_hash, invite_hash = NULL, invite_expires_at = NULL
WHERE people.invite_hash = @invite_hash AND people.invite_expires_at > @now AND NOT people.disabled
    AND EXISTS (SELECT 1 FROM people i WHERE i.id = people.invited_by AND NOT i.disabled AND NOT i.deleting AND (i.is_admin OR i.is_instructor
            OR EXISTS (SELECT 1 FROM organization_people m JOIN organizations o ON o.id = m.organization_id WHERE m.person_id = i.id AND m.owner AND o.retired_at IS NULL)))
RETURNING *;

-- name: SetResetLink :one
-- The one link that sets this person a new password: a newer one takes the place of the one before.
UPDATE people SET reset_hash = $2, reset_expires_at = $3 WHERE id = $1 RETURNING *;

-- name: ResetPassword :one
UPDATE people SET password_hash = @password_hash, reset_hash = NULL, reset_expires_at = NULL
WHERE reset_hash = @reset_hash AND reset_expires_at > @now AND NOT disabled AND NOT deleting
RETURNING *;

-- name: SetRoles :exec
-- An Admin role set here is no longer the OIDC group's to remove. The group grants it again at the next sign-in.
-- A disable ends the person's reset link, which would work again on Enable if it were left.
UPDATE people SET is_admin = $2, is_instructor = $3, disabled = $4, is_author = $5, admin_from_oidc = admin_from_oidc AND (is_admin = $2),
    reset_hash = CASE WHEN $4 THEN NULL ELSE reset_hash END
WHERE id = $1 AND NOT deleting;

-- name: DeletePersonSessions :exec
DELETE FROM sessions WHERE person_id = $1;

-- SetPassword replaces the password only while it is still the one the change checked. Whoever knew it needs no reset
-- link any more, so an open one ends.
-- name: SetPassword :execrows
UPDATE people SET password_hash = @new_hash, reset_hash = NULL WHERE id = @id AND password_hash = @checked_hash;

-- name: CountOtherSessions :one
-- The logins but keep's still live at now.
SELECT count(*) FROM sessions WHERE token_hash <> @keep AND expires_at > @now;

-- name: DeleteEveryOtherSession :exec
DELETE FROM sessions WHERE token_hash <> @keep;

-- name: DeleteOtherSessions :exec
DELETE FROM sessions WHERE person_id = $1 AND token_hash <> $2;

-- name: LinkLudusUser :execrows
UPDATE people SET ludus_user_id = $2, ludus_user_linked = true WHERE id = $1 AND ludus_user_id IS NULL;

-- The end of a person's Ludus binding, with what Guildhall knew of that Ludus user, its receipts and a shown key:
-- ClearLudusUser in tx.go.
-- name: clearReceipts :exec
DELETE FROM collection_receipts WHERE person_id = $1;

-- name: clearKeyShown :exec
DELETE FROM ludus_keys_shown WHERE person_id = $1;

-- name: clearBinding :exec
INSERT INTO ludus_unbound (person_id, at) VALUES (@id, @at) ON CONFLICT (person_id) DO UPDATE SET at = EXCLUDED.at;

-- name: clearUser :exec
UPDATE people SET ludus_user_id = NULL, ludus_user_linked = false, ludus_user_marker = '', ludus_user_attempted_at = NULL WHERE id = $1;

-- name: ListPersonRanges :many
SELECT id, state, number, ludus_range_id FROM ranges WHERE person_id = $1 ORDER BY id;

-- name: MarkPersonDeleting :exec
-- An Admin deleted the person; they cannot sign in while the job removes what they have.
UPDATE people SET deleting = true, disabled = true WHERE id = $1;

-- name: MarkInvitedDeleting :execrows
-- Someone who has not used their invite, which ends here. Whoever uses it first stays.
UPDATE people SET deleting = true, disabled = true WHERE id = $1 AND invite_hash IS NOT NULL;

-- name: MarkPersonErasing :exec
-- An Admin erases the person: the same, and their records and name go with them.
UPDATE people SET deleting = true, disabled = true, erasing = true WHERE id = $1;

-- name: PersonBusy :one
-- What holds up erasing a person: the Ranges they have, and the Submits not graded yet.
SELECT (SELECT count(*) FROM ranges r WHERE r.person_id = CAST(@person_id AS bigint)) AS ranges,
    (SELECT count(*) FROM attempts a WHERE a.person_id = CAST(@person_id AS bigint) AND a.graded_at IS NULL) AS submits;

-- name: PersonMade :one
-- What a person made or decided that others use: it stays when they are erased, without their name.
SELECT (SELECT count(*) FROM revisions v WHERE v.person = CAST(@person_id AS bigint)) AS revisions,
    (SELECT count(*) FROM releases r WHERE r.person = CAST(@person_id AS bigint) OR r.approver = CAST(@person_id AS bigint)) AS releases,
    (SELECT count(*) FROM assignments a WHERE a.created_by = @email) AS assignments,
    (SELECT count(*) FROM exam_takes t WHERE t.signed_by = @email AND t.person_id <> CAST(@person_id AS bigint)) AS sign_offs;

-- The erase queries take a person's email out of every row that outlives them, each table that keeps one by its text.
-- TestErasingLeavesNoName reads the whole database for one that is missing here.

-- name: EraseFromAssignments :exec
UPDATE assignments SET created_by = @gone WHERE created_by = @email;

-- name: EraseFromExams :exec
UPDATE exam_takes SET signed_by = CASE WHEN signed_by = @email THEN @gone ELSE signed_by END, ended_by = CASE WHEN ended_by = @email THEN @gone ELSE ended_by END
WHERE signed_by = @email OR ended_by = @email;

-- name: EraseFromDesigns :exec
UPDATE blueprints SET submitted_by = @gone WHERE submitted_by = @email;

-- name: EraseFromCourses :exec
UPDATE courses SET submitted_by = @gone WHERE submitted_by = @email;

-- name: EraseFromSources :exec
UPDATE sources SET created_by = CASE WHEN created_by = @email THEN @gone ELSE created_by END,
    commit_author = CASE WHEN strpos(lower(commit_author), '<' || @email || '>') > 0 THEN @gone ELSE commit_author END
WHERE created_by = @email OR strpos(lower(commit_author), '<' || @email || '>') > 0;

-- name: EraseFromRevisions :exec
UPDATE revisions SET email = CASE WHEN email = @email THEN @gone ELSE email END, linked_email = CASE WHEN linked_email = @email THEN @gone ELSE linked_email END
WHERE email = @email OR linked_email = @email;

-- name: CommitsNaming :many
SELECT id, commit_emails FROM revisions WHERE strpos(commit_emails, @email) > 0;

-- name: SetCommitEmails :exec
UPDATE revisions SET commit_emails = $2 WHERE id = $1;

-- name: EraseFromReleases :exec
UPDATE releases SET email = CASE WHEN email = @email THEN @gone ELSE email END, code_by = CASE WHEN code_by = @email THEN @gone ELSE code_by END,
    approver_email = CASE WHEN approver_email = @email THEN @gone ELSE approver_email END
WHERE email = @email OR code_by = @email OR approver_email = @email;

-- name: EraseFromComments :exec
UPDATE review_comments SET email = CASE WHEN email = @email THEN @gone ELSE email END, answered_by = CASE WHEN answered_by = @email THEN @gone ELSE answered_by END,
    done_by = CASE WHEN done_by = @email THEN @gone ELSE done_by END
WHERE email = @email OR answered_by = @email OR done_by = @email;

-- name: AddComment :exec
INSERT INTO review_comments (release_id, unit, title, path, line, about, body, email) VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: ListComments :many
-- A project's review comments, the newest release's first: every open one, and the newest 200 of all.
SELECT sqlc.embed(c), r.revision FROM review_comments c JOIN releases r ON r.id = c.release_id WHERE r.project_id = @project_id
    AND (c.done_by = '' OR c.id IN (SELECT x.id FROM review_comments x JOIN releases y ON y.id = x.release_id WHERE y.project_id = @project_id ORDER BY x.id DESC LIMIT 200))
ORDER BY r.id DESC, c.id;

-- name: CommentChanges :one
-- A number that grows with everything that happens to a project's comments.
SELECT CAST(coalesce(sum(c.changes), 0) AS bigint) FROM review_comments c JOIN releases r ON r.id = c.release_id WHERE r.project_id = $1;

-- name: AnswerComment :execrows
UPDATE review_comments SET answered_by = CASE WHEN answer = @answer THEN answered_by WHEN CAST(@answer AS text) = '' THEN '' ELSE @by END, answer = @answer,
    done_by = CASE WHEN NOT CAST(@done AS boolean) THEN '' WHEN done_by = '' THEN @by ELSE done_by END, changes = changes + 1
WHERE review_comments.id = @id AND review_comments.changes = @changes AND review_comments.release_id IN (SELECT r.id FROM releases r WHERE r.project_id = @project_id);

-- name: EraseFromReports :exec
UPDATE unit_reports SET closed_by = @gone WHERE closed_by = @email;

-- name: EraseFromTestRuns :exec
UPDATE test_runs SET email = @gone WHERE email = @email;

-- name: EraseFromAudit :exec
-- by_key is their email as an API key of theirs is named. What was done to them keeps their ID, which names nobody.
UPDATE audit_events SET principal = CASE WHEN principal IN (@email, @by_key) THEN @gone ELSE principal END,
    target = CASE WHEN target = 'person:' || @email THEN @target ELSE target END
WHERE principal IN (@email, @by_key) OR target = 'person:' || @email;

-- name: EraseLudusUserFromAudit :exec
-- The Ludus user an Admin linked to them may be called by their name.
UPDATE audit_events SET target = CAST(@gone AS text) WHERE target = 'ludus_user:' || CAST(@ludus_user AS text);

-- name: PeopleUpTo :one
-- How many people there are up to ID upto, and the last ID: fewer later means that someone was removed meanwhile.
SELECT count(*) AS n, CAST(coalesce(max(id), 0) AS bigint) AS last FROM people WHERE id <= @upto;

-- name: DeleteRecordExports :exec
-- Every export kept: any of them may hold the person.
DELETE FROM record_exports;

-- name: RemovePerson :exec
-- Their sessions go with them.
DELETE FROM people WHERE id = $1;

-- name: GetPersonByOIDC :one
SELECT * FROM people WHERE oidc_issuer = @issuer AND oidc_subject = @subject;

-- name: CreateOIDCPerson :one
-- Creates a person on their first OIDC sign-in, a Trainee unless in the Admin group, linked to their issuer and subject.
-- No row returns when the email was taken meanwhile.
INSERT INTO people (email, password_hash, is_admin, admin_from_oidc, oidc_issuer, oidc_subject, sso_at)
VALUES (@email, '', CAST(@in_admin_group AS boolean), CAST(@in_admin_group AS boolean), @issuer, @subject, @now)
ON CONFLICT (email) DO NOTHING
RETURNING *;

-- name: OIDCSignIn :one
-- Signs an existing person in through OIDC: one still linked to this issuer and subject when it writes, or, given the
-- verified email the provider sent (NULL when the sign-in found its subject linked), the person with that email whom an
-- Admin allowed to link through this issuer, or who has an unexpired invite and no linked identity. It links them and
-- ends the invite. A new link uses up the Admin's allowance; the linked identity signing in as usual leaves it waiting.
-- An identity linked anew takes the account over: a password someone set by the invite, and an open reset link, end
-- (keeps_password aside). A disabled person, or one not linked, is left unchanged: no row returns.
UPDATE people SET
    password_hash = CASE WHEN keeps_password OR (oidc_issuer = @issuer AND oidc_subject = @subject) THEN password_hash ELSE '' END,
    reset_hash = CASE WHEN keeps_password OR (oidc_issuer = @issuer AND oidc_subject = @subject) THEN reset_hash END,
    sso_link_issuer = CASE WHEN oidc_issuer = @issuer AND oidc_subject = @subject THEN sso_link_issuer END,
    oidc_issuer = @issuer, oidc_subject = @subject, sso_at = CAST(@now AS timestamptz),
    invite_hash = NULL, invite_expires_at = NULL
WHERE people.id = @id AND NOT people.disabled
    AND ((people.oidc_issuer = @issuer AND people.oidc_subject = @subject)
        OR (people.email = sqlc.narg(email) AND (people.sso_link_issuer = @issuer
            OR (people.oidc_subject IS NULL AND people.invite_hash IS NOT NULL AND people.invite_expires_at > CAST(@now AS timestamptz)
                AND EXISTS (SELECT 1 FROM people i WHERE i.id = people.invited_by AND NOT i.disabled AND NOT i.deleting AND (i.is_admin OR i.is_instructor
            OR EXISTS (SELECT 1 FROM organization_people m JOIN organizations o ON o.id = m.organization_id WHERE m.person_id = i.id AND m.owner AND o.retired_at IS NULL)))))))
RETURNING *;

-- name: SetGroupAdmin :one
UPDATE people SET is_admin = @is_admin, admin_from_oidc = @from_oidc WHERE id = @id RETURNING *;

-- name: SetSSOLink :one
-- Allows a person's next verified single sign-on through this issuer to link them, or with NULL stops it.
-- No row returns for a person being deleted.
UPDATE people SET sso_link_issuer = sqlc.narg(issuer) WHERE id = @id AND NOT deleting AND lms_id IS NULL RETURNING *;

-- name: SetAvatar :exec
UPDATE people SET avatar = $2 WHERE id = $1;

-- name: SetName :one
UPDATE people SET name = $2 WHERE id = $1 RETURNING *;

-- name: NamesFor :many
-- The names people chose, of those a person already meets in Guildhall by email: with everyone, of all; with staff, of who
-- works in Teach, the Forge or Admin; and always of who assigned something that reaches them.
SELECT p.email, p.name FROM people p WHERE p.name <> '' AND (CAST(@everyone AS boolean)
    OR CAST(@staff AS boolean) AND (p.is_admin OR p.is_instructor OR p.is_author)
    OR p.id = CAST(@person_id AS bigint)
    OR EXISTS (SELECT 1 FROM assignments a WHERE a.created_by = p.email AND (
        EXISTS (SELECT 1 FROM assignment_people ap WHERE ap.assignment_id = a.id AND ap.person_id = CAST(@person_id AS bigint))
        OR EXISTS (SELECT 1 FROM assignment_classes ac JOIN class_people cp ON cp.class_id = ac.class_id WHERE ac.assignment_id = a.id AND cp.person_id = CAST(@person_id AS bigint)))))
ORDER BY p.email;

-- name: InsertCoursePackage :exec
INSERT INTO course_packages (course_id, source, build_revision, fingerprint, zip_sha256, zip_size, zip, manifest,
    original_sha256, original_size, original, activity_key, publisher_aus)
VALUES (@course_id, @source, @build_revision, @fingerprint, @zip_sha256, @zip_size, @zip, @manifest,
    sqlc.narg(original_sha256), sqlc.narg(original_size), sqlc.narg(original), @activity_key, @publisher_aus);

-- name: ReleaseProjects :many
-- The project each version was released from.
SELECT project_id, CAST(coalesce(course_id, 0) AS bigint) AS course_id, CAST(coalesce(blueprint_id, 0) AS bigint) AS blueprint_id FROM releases;

-- name: CourseSources :many
-- Where each version with a frozen package came from, and how many publisher's AUs it holds, for the version list:
-- never the package itself.
SELECT course_id, source, publisher_aus FROM course_packages;

-- name: GetCoursePackage :one
-- A version's frozen package without its ZIPs.
SELECT source, build_revision, fingerprint, zip_sha256, zip_size, manifest, original_sha256, original_size, activity_key
FROM course_packages WHERE course_id = $1;

-- name: GetCoursePackageZip :one
SELECT zip FROM course_packages WHERE course_id = $1;

-- name: GetCoursePackageOriginal :one
SELECT original FROM course_packages WHERE course_id = $1 AND original IS NOT NULL;

-- name: InsertCourse :one
-- With the number it gets once Approved: one more than the Course's newest version that was.
INSERT INTO courses (slug, version, digest, title, description, style, units, submitted_by, objectives, automatic, tags)
VALUES (@slug, (SELECT coalesce(max(o.version), 0) + 1 FROM courses o WHERE o.slug = @slug AND o.approved_at IS NOT NULL),
    @digest, @title, @description, @style, @units, @submitted_by, @objectives, @automatic, @tags)
RETURNING id, version;

-- name: SaveCourseFile :exec
INSERT INTO course_files (course_id, path, data) VALUES ($1, $2, $3);

-- name: ListCourses :many
SELECT * FROM courses ORDER BY slug, id;

-- name: LiveUnits :many
-- The units of each version of a Course that was ever live, newest first.
SELECT units FROM courses WHERE slug = $1 AND approved_at IS NOT NULL ORDER BY id DESC;

-- name: GetCourse :one
SELECT * FROM courses WHERE id = $1;

-- name: GetCourseNotebook :one
SELECT revision, notes, report FROM course_notebooks WHERE course_id = $1 AND person_id = $2;

-- name: SaveCourseNotebook :exec
-- The caller checks the expected revision in the same write transaction.
INSERT INTO course_notebooks (course_id, person_id, revision, notes, report)
VALUES (@course_id, @person_id, 1, @notes, @report)
ON CONFLICT (course_id, person_id) DO UPDATE SET
    revision = course_notebooks.revision + 1, notes = excluded.notes, report = excluded.report;

-- name: ApproveCourse :execrows
UPDATE courses SET status = 'approved', approved_at = now() WHERE id = $1 AND status = 'candidate';

-- name: RetireCourse :one
UPDATE courses SET status = 'retired' WHERE id = $1 AND status = 'approved' RETURNING slug, version;

-- name: ListCourseBanners :many
-- The Course versions that brought a banner.png.
SELECT course_id FROM course_files WHERE path = 'banner.png';

-- name: ListCourseFiles :many
SELECT path, data FROM course_files WHERE course_id = $1 ORDER BY path;

-- name: ListCourseFilesIn :many
-- The files of a Course version at the paths given (an In list), such as the pages a Course shows.
SELECT path, data FROM course_files WHERE course_id = @course_id AND strpos(@paths, '//' || path || '//') > 0;

-- name: FaceCourse :one
-- The Course's face, which people see: its active Approved version, else the one approved last (as baseline in
-- internal/catalog).
SELECT * FROM courses WHERE slug = $1 AND approved_at IS NOT NULL ORDER BY status = 'approved' DESC, approved_at DESC LIMIT 1;

-- name: GetCourseFile :one
SELECT data FROM course_files WHERE course_id = $1 AND path = $2;

-- name: SetCoursePublic :execrows
-- Through a current version only, checked in the same statement: none when version id is replaced or retired.
INSERT INTO course_settings (slug, public) SELECT slug, @public FROM courses WHERE id = @id AND status IN ('candidate', 'approved')
ON CONFLICT (slug) DO UPDATE SET public = EXCLUDED.public;

-- name: ListPublicCourses :many
SELECT slug FROM course_settings WHERE public ORDER BY slug;

-- name: SetCourseScoreboard :execrows
-- A new row is Private, as a Course with no row is. Through a current version only, as SetCoursePublic.
INSERT INTO course_settings (slug, scoreboard) SELECT slug, @scoreboard FROM courses WHERE id = @id AND status IN ('candidate', 'approved')
ON CONFLICT (slug) DO UPDATE SET scoreboard = EXCLUDED.scoreboard;

-- name: ListScoreboardCourses :many
SELECT slug FROM course_settings WHERE scoreboard ORDER BY slug;

-- name: BoardsToArchive :many
-- The live boards of CTF slug, or of its Assignment id alone, each on the release the Assignment gives, but those
-- already kept: archiveBoards in internal/catalog keeps them.
SELECT a.* FROM assignments a JOIN courses c ON c.id = a.course_id
WHERE a.slug = @slug AND c.style = 'ctf' AND (CAST(@id AS bigint) = 0 OR a.id = @id)
    AND NOT EXISTS (SELECT 1 FROM board_archives b WHERE b.course_id = c.id AND b.assignment_id = a.id)
ORDER BY a.created_at DESC, a.id DESC;

-- name: AddBoardArchive :exec
INSERT INTO board_archives (course_id, assignment_id, created_at, opens_on, closes_on, classes) VALUES ($1, $2, $3, $4, $5, $6);

-- name: AddBoardArchiveMembers :exec
-- The members the Assignment reaches now.
INSERT INTO board_archive_members (course_id, assignment_id, person_id)
SELECT CAST(@course_id AS bigint), CAST(@assignment_id AS bigint), x.person_id FROM (
    SELECT ap.person_id FROM assignment_people ap WHERE ap.assignment_id = @assignment_id
    UNION SELECT cp.person_id FROM assignment_classes ac JOIN class_people cp ON cp.class_id = ac.class_id WHERE ac.assignment_id = @assignment_id
) x;

-- name: ListBoardArchives :many
-- The boards CTF version $1 had when it stopped being the Approved version, newest Assignment first.
SELECT assignment_id, created_at, opens_on, closes_on, classes FROM board_archives WHERE course_id = $1
ORDER BY created_at DESC, assignment_id DESC;

-- name: ListBoardArchiveMembers :many
-- The members each of CTF version $1's kept boards reached.
SELECT m.assignment_id, p.id, p.email, p.avatar FROM board_archive_members m JOIN people p ON p.id = m.person_id
WHERE m.course_id = $1 ORDER BY p.email;

-- name: ListVersionScores :many
-- Every graded Attempt at the Range Units of one Course version, oldest first, for its scoreboards: a CTF ranks its
-- current version only, so a new Approval starts a fresh board. An Exam's Attempts (those with an Assignment) are
-- private to its review, so they never score, even after the Course is replaced by a CTF.
SELECT a.person_id, a.unit, a.points, a.created_at, a.id FROM attempts a
WHERE a.simulation_id=0 AND a.course_id = $1 AND a.graded_at IS NOT NULL AND NOT a.given_back AND a.assignment_id IS NULL
ORDER BY a.created_at, a.id;

-- name: AddRangeCheck :exec
INSERT INTO range_checks (range_id, check_key, vm, path, flag, source) VALUES ($1, $2, $3, $4, $5, $6);

-- name: SetLogsSince :exec
UPDATE ranges SET logs_since = $2 WHERE id = $1;

-- name: SetLogMarks :exec
UPDATE ranges SET log_marks = $2 WHERE id = $1;

-- name: ListRangeChecks :many
SELECT * FROM range_checks WHERE range_id = $1 ORDER BY check_key;

-- name: UnitRange :one
-- The person's Range of a Range Unit; one at a time.
SELECT * FROM ranges WHERE ranges.person_id = $1 AND ranges.course = $2 AND ranges.unit = $3
AND NOT EXISTS (SELECT 1 FROM simulation_seats z WHERE z.range_id=ranges.id);

-- name: ListPersonReleases :many
-- The release of each Course that each of some people (db.Who) is on, the one that decides last: of those an Assignment or
-- Campaign that has not closed gives them the newest, then the one they started.
SELECT CAST(x.person_id AS bigint) AS person_id, x.slug, CAST(x.course_id AS bigint) AS course_id, CAST(x.rule AS bigint) AS rule FROM (
    SELECT cp.person_id, cc.slug, cc.course_id, 1 AS rule FROM campaign_courses cc JOIN assignments a ON a.id = cc.assignment_id
    JOIN assignment_classes ac ON ac.assignment_id = a.id JOIN class_people cp ON cp.class_id = ac.class_id WHERE a.closes_on IS NULL OR a.closes_on >= CAST(@today AS text)
    UNION ALL
    SELECT ap.person_id, a.slug, a.course_id, 1 FROM assignments a JOIN assignment_people ap ON ap.assignment_id = a.id
    WHERE a.kind = 'course' AND (a.closes_on IS NULL OR a.closes_on >= CAST(@today AS text))
    UNION ALL
    SELECT cp.person_id, a.slug, a.course_id, 1 FROM assignments a JOIN assignment_classes ac ON ac.assignment_id = a.id JOIN class_people cp ON cp.class_id = ac.class_id
    WHERE a.kind = 'course' AND (a.closes_on IS NULL OR a.closes_on >= CAST(@today AS text))
    UNION ALL
    SELECT person_id, slug, course_id, 2 FROM course_people
) x WHERE x.person_id BETWEEN CAST(@from_person AS bigint) AND CAST(@to_person AS bigint) ORDER BY x.rule, x.course_id;

-- name: StartRelease :exec
-- The person starts the Course on release id, unless they started it on one before.
INSERT INTO course_people (person_id, slug, course_id) SELECT CAST(@person_id AS bigint), slug, id FROM courses WHERE id = @id AND style <> 'exam'
ON CONFLICT (person_id, slug) DO NOTHING;

-- name: ListStarted :many
-- Who started the Course, and on which release.
SELECT person_id, course_id FROM course_people WHERE slug = $1;

-- name: BeingGraded :many
-- The people with a Submit of the Course that is not graded yet.
SELECT DISTINCT person_id FROM attempts WHERE simulation_id=0 AND course = $1 AND graded_at IS NULL;

-- name: MoveStarted :exec
-- The person, who started the Course, goes on with release id.
UPDATE course_people SET course_id = @course_id WHERE person_id = @person_id AND slug = @slug;

-- name: StartedOn :one
-- The release the person started the Course on.
SELECT course_id FROM course_people WHERE person_id = $1 AND slug = $2;

-- name: AddCourseDesign :exec
INSERT INTO course_designs (course_id, slug, blueprint_id) VALUES ($1, $2, $3);

-- name: ListCourseDesigns :many
SELECT * FROM course_designs ORDER BY course_id, slug;

-- name: CourseDesign :one
-- The Range design release the Range Units of Course release course_id on design slug launch.
SELECT b.* FROM course_designs d JOIN blueprints b ON b.id = d.blueprint_id WHERE d.course_id = $1 AND d.slug = $2;

-- name: GiveRelease :exec
-- An Assignment gives release course_id to who has not started its Course.
UPDATE assignments SET course_id = $2 WHERE id = $1;

-- name: GiveCampaignRelease :exec
UPDATE campaign_courses SET course_id = $3 WHERE assignment_id = $1 AND slug = $2;

-- name: ApprovedCourse :one
-- The Approved version of a Course.
SELECT id FROM courses WHERE slug = $1 AND status = 'approved';

-- name: ApprovedBlueprint :one
-- The Approved version of a Blueprint.
SELECT * FROM blueprints WHERE slug = $1 AND status = 'approved' ORDER BY id DESC LIMIT 1;

-- name: InsertAttempt :one
INSERT INTO attempts (person_id, course, unit, course_id, range_id, answers, xp, assignment_id, logs_since, logs_until, log_marks, log_ends, launch_id, action, range_confirmed,simulation_id)
VALUES (@person_id, @course, @unit, @course_id, @range_id, @answers, @xp, @assignment_id,
    @logs_since, @logs_until, @log_marks, @log_ends, sqlc.narg(launch_id), sqlc.narg(action), @range_confirmed,@simulation_id) RETURNING *;

-- name: LaunchAttemptByAction :one
-- The Attempt action $2 made on launch $1, if any.
SELECT * FROM attempts WHERE launch_id = $1 AND action = $2;

-- name: LaunchOutcome :one
-- The ordinary Attempt holding launch $1's one outcome, if any. One given back holds none.
SELECT * FROM attempts WHERE launch_id = $1 AND assignment_id IS NULL AND NOT given_back;

-- name: AttemptEarned :one
-- Whether Attempt $1 is the first pass of its unit, which earned its XP.
SELECT EXISTS (SELECT 1 FROM unit_passes WHERE attempt_id = $1);

-- name: LatestLaunchAttempt :one
-- The latest Attempt made on launch $1.
SELECT * FROM attempts WHERE launch_id = $1 ORDER BY id DESC LIMIT 1;

-- name: GetAttempt :one
SELECT * FROM attempts WHERE id = $1;

-- name: WaitingExamAttempts :many
-- The Submits of an Exam on Range $1 not graded yet.
SELECT * FROM attempts WHERE range_id = $1 AND assignment_id IS NOT NULL AND graded_at IS NULL ORDER BY id;

-- name: GradeAttempt :execrows
UPDATE attempts SET graded_at = now(), points = @points, total = @total, passed = @passed, results = @results, note = @note, given_back = @given_back, incomplete = @incomplete
WHERE id = @id AND graded_at IS NULL;

-- name: HoldAttempt :exec
-- An Attempt that cannot be graded yet, and why. By the time it is, its Range may be another, so that is asked again.
UPDATE attempts SET note = $2, range_confirmed = false WHERE id = $1 AND graded_at IS NULL;

-- name: PassUnit :exec
INSERT INTO unit_passes (person_id, course, unit, attempt_id, passed_at) VALUES ($1, $2, $3, $4, now())
ON CONFLICT DO NOTHING;

-- name: ListAttempts :many
-- A person's Attempts at one Course's Range Units, newest first; earned when it is the first pass of its unit.
SELECT sqlc.embed(attempts), CAST(unit_passes.attempt_id IS NOT NULL AS boolean) AS earned
FROM attempts LEFT JOIN unit_passes ON unit_passes.attempt_id = attempts.id
    AND unit_passes.person_id = attempts.person_id AND unit_passes.course = attempts.course AND unit_passes.unit = attempts.unit -- its key
WHERE attempts.simulation_id=0 AND attempts.person_id = $1 AND attempts.course = $2 ORDER BY attempts.id DESC;

-- name: HintsOpened :many
SELECT unit, check_key, opened FROM hints_opened WHERE person_id = $1 AND course_id = $2 ORDER BY unit, check_key;

-- name: OpenHint :exec
-- Opens a Check's hints up to opened; one asked for twice opens once.
INSERT INTO hints_opened (person_id, course_id, unit, check_key, opened) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (person_id, course_id, unit, check_key) DO UPDATE SET opened = excluded.opened, opened_at = now()
WHERE hints_opened.opened < excluded.opened;

-- name: OpenReports :one
-- How many reports on a Course are open: a person's on one unit, all of theirs, and everyone's.
SELECT count(CASE WHEN person_id = @person_id AND unit = @unit THEN 1 END) AS here, count(CASE WHEN person_id = @person_id THEN 1 END) AS theirs, count(*) AS every
FROM unit_reports WHERE course = @course AND closed_at IS NULL;

-- name: SameReport :one
SELECT EXISTS (SELECT 1 FROM unit_reports WHERE person_id = $1 AND course_id = $2 AND unit = $3 AND kind = $4 AND note = $5 AND closed_at IS NULL);

-- name: AddReport :exec
INSERT INTO unit_reports (person_id, course_id, course, unit, title, kind, note) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: ListReports :many
-- The open reports on a Course, oldest first, or the 50 closed last. Who sent one is not among it.
SELECT u.id, u.unit, u.title, u.kind, u.note, u.created_at, u.closed_at, u.closed_by, u.reason, c.version
FROM unit_reports u JOIN courses c ON c.id = u.course_id WHERE u.course = @course AND (u.closed_at IS NOT NULL) = CAST(@closed AS boolean)
ORDER BY u.closed_at DESC, u.id LIMIT CASE WHEN CAST(@closed AS boolean) THEN 50 ELSE 1000 END;

-- name: CloseReport :execrows
UPDATE unit_reports SET closed_at = now(), closed_by = $3, reason = $4 WHERE id = $1 AND course = $2 AND closed_at IS NULL;

-- name: ListUnitPasses :many
SELECT unit_passes.course, unit_passes.unit, unit_passes.passed_at, attempts.xp
FROM unit_passes JOIN attempts ON attempts.id = unit_passes.attempt_id WHERE unit_passes.person_id = $1;

-- name: ListXP :many
-- Each person's XP, earned by the Attempts that first passed their Range Units; of some people (db.Who).
SELECT unit_passes.person_id, CAST(sum(attempts.xp) AS integer) AS xp
FROM unit_passes JOIN attempts ON attempts.id = unit_passes.attempt_id
WHERE unit_passes.person_id BETWEEN CAST(@from_person AS bigint) AND CAST(@to_person AS bigint)
GROUP BY unit_passes.person_id;

-- name: GetDependencyVersion :one
SELECT * FROM dependencies WHERE kind = $1 AND name = $2 AND version = $3 AND digest = $4;

-- name: SetBlueprintPublic :execrows
-- Through a current version only, checked in the same statement: none when version id is replaced or retired.
INSERT INTO blueprint_settings (slug, public) SELECT slug, @public FROM blueprints WHERE id = @id AND status IN ('candidate', 'approved')
ON CONFLICT (slug) DO UPDATE SET public = EXCLUDED.public;

-- name: ExamDesign :one
-- Whether an Exam launches the Blueprint slug: one that is live, or that an Assignment still gives on day @today.
SELECT CAST(EXISTS (SELECT 1 FROM course_designs d JOIN courses c ON c.id = d.course_id
    WHERE d.slug = @slug AND c.style = 'exam' AND (c.status = 'approved'
        OR EXISTS (SELECT 1 FROM assignments a WHERE a.kind = 'course' AND a.slug = c.slug AND a.closes_on >= CAST(@today AS text)))) AS boolean) AS exam;

-- name: ExamOpenDesigns :many
-- The Public Range designs that an Exam's version launches: none, while anyone may take it.
SELECT d.slug FROM course_designs d JOIN courses c ON c.id = d.course_id
WHERE c.id = @course_id AND c.style = 'exam' AND NOT EXISTS (SELECT 1 FROM blueprint_settings s WHERE s.slug = d.slug AND NOT s.public)
ORDER BY d.slug;

-- name: ListPrivateBlueprints :many
SELECT slug FROM blueprint_settings WHERE NOT public ORDER BY slug;

-- name: CreateAssignment :one
INSERT INTO assignments (kind, slug, opens_on, closes_on, due_on, created_by, course_id) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id;

-- name: UpdateAssignment :execrows
UPDATE assignments SET kind = $2, slug = $3, opens_on = $4, closes_on = $5, due_on = $6, course_id = $7 WHERE id = $1;

-- name: DeleteAssignment :one
DELETE FROM assignments WHERE id = $1 RETURNING kind, slug;

-- name: AssignmentReach :many
-- Whom an Assignment names, for what a change of it says: its people, then its Classes.
SELECT CAST('person' AS text) AS kind, ap.person_id AS id FROM assignment_people ap WHERE ap.assignment_id = @id
UNION ALL SELECT CAST('class' AS text), ac.class_id FROM assignment_classes ac WHERE ac.assignment_id = @id
ORDER BY 1 DESC, 2;

-- name: ClearAssignmentPeople :exec
DELETE FROM assignment_people WHERE assignment_id = $1;

-- name: AddAssignmentPeople :execrows
-- People being deleted are left out, and those of another LMS. person_ids is an In list.
INSERT INTO assignment_people (assignment_id, person_id)
SELECT CAST(@assignment_id AS bigint), id FROM people WHERE strpos(@person_ids, '//' || CAST(id AS text) || '//') > 0 AND NOT deleting AND lms_id IS NULL;

-- name: ListAssignments :many
SELECT * FROM assignments ORDER BY created_at DESC, id DESC;

-- name: ListAssignmentPeople :many
-- The people each Assignment reaches: named on it, or in a Class it names now. Direct is true when named.
SELECT CAST(x.assignment_id AS bigint) AS assignment_id, p.id, p.email, p.avatar, CAST(max(CASE WHEN x.direct THEN 1 ELSE 0 END) = 1 AS boolean) AS direct
FROM (
    SELECT assignment_id, person_id, true AS direct FROM assignment_people
    UNION ALL
    SELECT ac.assignment_id, cp.person_id, false FROM assignment_classes ac JOIN class_people cp ON cp.class_id = ac.class_id
) x JOIN people p ON p.id = x.person_id
GROUP BY x.assignment_id, p.id, p.email, p.avatar ORDER BY p.email;

-- name: ClearAssignmentClasses :exec
DELETE FROM assignment_classes WHERE assignment_id = $1;

-- name: AddAssignmentClasses :execrows
INSERT INTO assignment_classes (assignment_id, class_id)
SELECT CAST(@assignment_id AS bigint), id FROM classes WHERE strpos(@class_ids, '//' || CAST(id AS text) || '//') > 0;

-- name: ListAssignmentClasses :many
SELECT ac.assignment_id, c.id, c.name FROM assignment_classes ac JOIN classes c ON c.id = ac.class_id ORDER BY c.key;

-- name: GetAssignmentPerson :one
-- The person, when the Assignment reaches them now or they started a sitting of an Exam through it.
SELECT p.id, p.email, p.avatar FROM people p WHERE p.id = @person_id AND (
    EXISTS (SELECT 1 FROM assignment_people ap WHERE ap.assignment_id = @assignment_id AND ap.person_id = p.id)
    OR EXISTS (SELECT 1 FROM assignment_classes ac JOIN class_people cp ON cp.class_id = ac.class_id WHERE ac.assignment_id = @assignment_id AND cp.person_id = p.id)
    OR EXISTS (SELECT 1 FROM exam_takes t WHERE t.assignment_id = @assignment_id AND t.person_id = p.id));

-- name: PersonAssignments :many
-- The Assignments that reach one person.
-- Membership of a Class is read here, at each check, so joining or leaving takes effect at once.
SELECT a.* FROM assignments a WHERE a.id IN (
    SELECT assignment_id FROM assignment_people WHERE assignment_people.person_id = $1
    UNION
    SELECT ac.assignment_id FROM assignment_classes ac JOIN class_people cp ON cp.class_id = ac.class_id WHERE cp.person_id = $1
);

-- name: PersonEveryAssignment :many
-- The Assignments that reach one person, and those they sat an Exam through that no longer do.
SELECT a.* FROM assignments a WHERE a.id IN (
    SELECT assignment_id FROM assignment_people WHERE assignment_people.person_id = $1
    UNION SELECT ac.assignment_id FROM assignment_classes ac JOIN class_people cp ON cp.class_id = ac.class_id WHERE cp.person_id = $1
    UNION SELECT assignment_id FROM exam_takes WHERE exam_takes.person_id = $1
    UNION SELECT assignment_id FROM attempts WHERE attempts.person_id = $1 AND assignment_id IS NOT NULL
);

-- name: RecordLaunch :exec
INSERT INTO blueprint_launches (person_id, slug) VALUES ($1, $2)
ON CONFLICT (person_id, slug) DO UPDATE SET launched_at = now();

-- name: RecordCourseLaunch :exec
INSERT INTO course_launches (person_id, course) VALUES ($1, $2)
ON CONFLICT (person_id, course) DO UPDATE SET launched_at = now();

-- name: RecordCourseVersionLaunch :exec
INSERT INTO course_version_launches (person_id, course_id) VALUES ($1, $2)
ON CONFLICT (person_id, course_id) DO UPDATE SET launched_at = now();

-- name: ListBlueprintLaunches :many
SELECT person_id, slug, launched_at FROM blueprint_launches;

-- name: GetAssignment :one
SELECT * FROM assignments WHERE id = $1;

-- name: ListAllUnitPasses :many
-- The first pass of each Range Unit by some people (db.Who).
SELECT person_id, course, unit, passed_at FROM unit_passes WHERE person_id BETWEEN CAST(@from_person AS bigint) AND CAST(@to_person AS bigint);

-- name: ListHeldRanges :many
-- Every Range held now, with the Blueprint it was launched from, for the Assignments page.
SELECT r.id, r.person_id, r.course, r.unit, b.slug, b.name, r.state, r.ends_at, r.created_at, r.exam, r.sitting
FROM ranges r JOIN blueprints b ON b.id = r.blueprint_id WHERE NOT EXISTS (SELECT 1 FROM simulation_seats z WHERE z.range_id=r.id) ORDER BY r.id;

-- name: CourseVersionWorkers :one
-- How many people worked on Course version $1, as the standing counts it (ListVersionActivity): started, made an Attempt at it,
-- launched one of its Range Units or AUs, or took a sitting on it.
SELECT CAST(count(DISTINCT x.person_id) AS integer) FROM (
    SELECT a.person_id FROM attempts a WHERE a.simulation_id=0 AND a.course_id = CAST($1 AS bigint)
    UNION SELECT v.person_id FROM course_version_launches v WHERE v.course_id = CAST($1 AS bigint)
    UNION SELECT s.person_id FROM course_starts s WHERE s.course_id = CAST($1 AS bigint)
    UNION SELECT g.person_id FROM registrations g JOIN launches l ON l.registration_id = g.id WHERE g.course_id = CAST($1 AS bigint)
    UNION SELECT e.person_id FROM exam_takes e WHERE e.course_id = CAST($1 AS bigint)
) x;

-- name: ListClasses :many
SELECT * FROM classes ORDER BY key;

-- name: ListClassMembers :many
SELECT cp.class_id, p.id, p.email, p.name, p.avatar, p.deleting FROM class_people cp JOIN people p ON p.id = cp.person_id ORDER BY p.email, cp.class_id;

-- name: ClassesOf :many
-- The Classes one person learns in.
SELECT class_id FROM class_people WHERE person_id = $1 ORDER BY class_id;

-- name: LearnsIn :one
SELECT EXISTS (SELECT 1 FROM class_people WHERE class_id = @class_id AND person_id = @person_id);

-- name: LearnerClassNames :many
SELECT c.name FROM class_people p JOIN classes c ON c.id = p.class_id
WHERE p.person_id = $1 ORDER BY c.key;

-- name: GetClass :one
SELECT * FROM classes WHERE id = $1;

-- name: CreateClass :one
INSERT INTO classes (name, key, organization_id) VALUES ($1, $2, $3) RETURNING id;

-- name: ListClassInstructors :many
-- Who teaches each Class now. Whoever is disabled or no longer staff does not, and does again once that is undone.
SELECT ci.class_id, p.id, p.email, p.name, p.avatar FROM class_instructors ci JOIN people p ON p.id = ci.person_id
WHERE NOT p.disabled AND NOT p.deleting AND (p.is_admin OR p.is_instructor) ORDER BY p.email;

-- name: AddClassInstructor :execrows
INSERT INTO class_instructors (class_id, person_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: RemoveClassInstructor :execrows
DELETE FROM class_instructors WHERE class_id = $1 AND person_id = $2;

-- name: RenameClass :execrows
UPDATE classes SET name = $2, key = $3, organization_id = $4 WHERE id = $1;

-- name: DeleteClass :one
DELETE FROM classes WHERE id = $1 RETURNING name;

-- name: AddClassPerson :execrows
-- Nobody being deleted joins a Class, nor an account of another LMS. Whoever is in it already stays as they are.
INSERT INTO class_people (class_id, person_id) SELECT CAST(@class_id AS bigint), p.id FROM people p
WHERE p.id = @person_id AND NOT p.deleting AND p.lms_id IS NULL
ON CONFLICT (class_id, person_id) DO NOTHING;

-- name: RemoveClassPerson :execrows
DELETE FROM class_people WHERE class_id = $1 AND person_id = $2;

-- name: ListWorkedOn :many
-- What one person worked on in each Course version and sitting (0 outside an Exam), the last first: a Range
-- Unit (unit) they submitted or launched a Range of, or an AU (au, its index) launched Normal,
-- as the standing reads launches; au is -1 for a Range Unit named by key. A launch of a version's Range
-- Unit whose Range is gone with no Attempt is kept too, naming no unit: the version is still the one worked on.
SELECT CAST(x.course_id AS bigint) AS course_id, CAST(x.sitting AS bigint) AS sitting, CAST(x.unit AS text) AS unit, CAST(x.au AS integer) AS au FROM (
    SELECT course_id, coalesce(assignment_id, 0) AS sitting, unit, -1 AS au, created_at AS at FROM attempts
        WHERE attempts.simulation_id=0 AND attempts.person_id = $1 AND course_id IS NOT NULL
    UNION ALL
    SELECT course_id, sitting, unit, -1, created_at FROM ranges WHERE NOT EXISTS (SELECT 1 FROM simulation_seats z WHERE z.range_id=ranges.id) AND ranges.person_id = $1 AND course_id IS NOT NULL AND unit <> ''
    UNION ALL
    SELECT g.course_id, g.sitting, '', l.au_index, l.created_at FROM launches l JOIN registrations g ON g.id = l.registration_id
        WHERE g.person_id = $1 AND l.mode = 'Normal'
    UNION ALL
    SELECT course_id, 0, '', -1, launched_at FROM course_version_launches WHERE course_version_launches.person_id = $1
    UNION ALL SELECT course_id, 0, '', -1, started_at FROM course_starts WHERE course_starts.person_id = $1
) x GROUP BY x.course_id, x.sitting, x.unit, x.au ORDER BY max(x.at) DESC;

-- name: ListPersonBlueprintLaunches :many
SELECT slug, launched_at FROM blueprint_launches WHERE person_id = $1;

-- name: TakeExam :one
-- The person's sitting of an Exam through an Assignment, made if new on Course version course_id and locked until
-- the transaction ends. A sitting keeps the version it was first bound to.
INSERT INTO exam_takes (assignment_id, person_id, course_id) VALUES ($1, $2, $3)
ON CONFLICT (assignment_id, person_id) DO UPDATE SET course_id = coalesce(exam_takes.course_id, EXCLUDED.course_id) RETURNING *;

-- name: EndExam :execrows
-- An Instructor ends a person's Exam early; one already ended stays as it was.
INSERT INTO exam_takes (assignment_id, person_id, ended_at, ended_by, course_id) VALUES ($1, $2, now(), $3, $4)
ON CONFLICT (assignment_id, person_id) DO UPDATE SET ended_at = now(), ended_by = EXCLUDED.ended_by,
    course_id = coalesce(exam_takes.course_id, EXCLUDED.course_id) WHERE exam_takes.ended_at IS NULL;

-- name: ListExamTakes :many
-- The sittings of some people (db.Who), through one Assignment when it is given, with who sits each.
SELECT sqlc.embed(exam_takes), people.email, people.avatar FROM exam_takes JOIN people ON people.id = exam_takes.person_id
WHERE (CAST(sqlc.narg(assignment_id) AS bigint) IS NULL OR exam_takes.assignment_id = sqlc.narg(assignment_id))
    AND exam_takes.person_id BETWEEN CAST(@from_person AS bigint) AND CAST(@to_person AS bigint);

-- name: ExamStarted :one
-- Whether anyone has started a sitting of an Exam through the Assignment.
SELECT EXISTS (SELECT 1 FROM exam_takes WHERE assignment_id = $1);

-- name: ListStartedAssignments :many
SELECT DISTINCT assignment_id FROM exam_takes;

-- name: ListExamSubmits :many
-- How many Submits each of some people (db.Who) used at each Range Unit through each Assignment, and when the last was.
SELECT CAST(assignment_id AS bigint) AS assignment_id, person_id, unit, CAST(count(*) AS integer) AS submits, CAST(max(created_at) AS timestamptz) AS last_at
FROM attempts WHERE assignment_id IS NOT NULL AND NOT given_back
    AND (CAST(sqlc.narg(only_assignment) AS bigint) IS NULL OR assignment_id = sqlc.narg(only_assignment))
    AND person_id BETWEEN CAST(@from_person AS bigint) AND CAST(@to_person AS bigint)
GROUP BY assignment_id, person_id, unit;

-- name: CountReviews :many
-- The sittings of Exams that have begun and are not signed off, counted by the Exam version sat, whether the sitting is
-- over, and how many Submits it used.
SELECT c.id, c.slug, c.version, c.units, CAST(x.ended AS boolean) AS ended, CAST(x.submits AS integer) AS submits, CAST(count(*) AS integer) AS sittings
FROM (
    SELECT coalesce(t.course_id, a.course_id) AS course_id, coalesce(t.ended_at IS NOT NULL, false) OR a.closes_on < CAST(@today AS text) AS ended,
        (SELECT count(*) FROM attempts n WHERE n.assignment_id = a.id AND n.person_id = p.person_id AND NOT n.given_back) AS submits
    FROM (
        SELECT assignment_id, person_id FROM assignment_people
        UNION SELECT ac.assignment_id, cp.person_id FROM assignment_classes ac JOIN class_people cp ON cp.class_id = ac.class_id
        UNION SELECT assignment_id, person_id FROM exam_takes
    ) p JOIN assignments a ON a.id = p.assignment_id LEFT JOIN exam_takes t ON t.assignment_id = p.assignment_id AND t.person_id = p.person_id
    WHERE a.kind = 'course' AND a.opens_on <= CAST(@today AS text) AND a.closes_on IS NOT NULL AND coalesce(t.result, '') = ''
) x JOIN courses c ON c.id = x.course_id
WHERE c.style = 'exam' GROUP BY c.id, c.slug, c.version, c.units, x.ended, x.submits;

-- name: CountForgeWaits :one
-- The projects whose newest release waits for the person: Projects (internal/catalog) marks the same ones.
SELECT count(*) FROM releases l WHERE l.id = (SELECT max(x.id) FROM releases x WHERE x.project_id = l.project_id) AND (
    (l.state = 'review' AND (l.email <> @email OR NOT CAST(@second AS boolean))
        AND NOT EXISTS (SELECT 1 FROM release_reviewers rr JOIN people u ON u.id = rr.person_id
            WHERE rr.release_id = l.id AND u.email <> @email AND (u.is_admin OR u.is_author) AND NOT u.disabled AND NOT u.deleting))
    OR (l.state = 'approved' AND (l.email = @email OR CAST(@admin AS boolean)))
    OR (l.state = 'returned' AND l.email = @email AND l.revision = (SELECT max(r.number) FROM revisions r WHERE r.project_id = l.project_id)));

-- name: CountExamSubmits :one
SELECT CAST(count(*) AS integer) FROM attempts WHERE assignment_id = $1 AND person_id = $2 AND unit = $3 AND NOT given_back;

-- name: SignOffExam :execrows
-- An Instructor signs off a person's Exam; one already signed off stays as it was.
INSERT INTO exam_takes (assignment_id, person_id, result, note, signed_by, signed_at, course_id, insider) VALUES ($1, $2, $3, $4, $5, now(), $6, $7)
ON CONFLICT (assignment_id, person_id) DO UPDATE SET result = EXCLUDED.result, note = EXCLUDED.note, signed_by = EXCLUDED.signed_by,
    signed_at = now(), insider = EXCLUDED.insider, course_id = coalesce(exam_takes.course_id, EXCLUDED.course_id) WHERE exam_takes.result = '';

-- name: KeepStaffSittings :exec
-- Before a person's roles change: the staff role they have now stays on record in every sitting they are in.
UPDATE exam_takes SET insider = (SELECT CASE WHEN p.is_admin THEN 'was an Admin during this Exam' WHEN p.is_instructor THEN 'was an Instructor during this Exam'
    ELSE 'was an Author during this Exam' END FROM people p WHERE p.id = exam_takes.person_id)
WHERE exam_takes.person_id = $1 AND result = '' AND insider = ''
    AND EXISTS (SELECT 1 FROM people s WHERE s.id = exam_takes.person_id AND (s.is_admin OR s.is_instructor OR s.is_author));

-- name: ListStaff :many
SELECT id, is_admin, is_instructor, is_author FROM people WHERE is_admin OR is_instructor OR is_author;

-- name: ListExamMakers :many
-- Who had a hand in each Exam version, or in the one given: who saved any revision of its project, made its release or
-- linked the repository it comes from or came from, with the emails its commits name.
SELECT CAST(l.course_id AS bigint) AS course_id, r.person, r.email, r.commit_emails
FROM releases l JOIN courses c ON c.id = l.course_id JOIN revisions r ON r.project_id = l.project_id
WHERE c.style = 'exam' AND (CAST(sqlc.narg(only_course) AS bigint) IS NULL OR c.id = sqlc.narg(only_course))
UNION SELECT CAST(l.course_id AS bigint), l.person, l.email, '' FROM releases l JOIN courses c ON c.id = l.course_id
WHERE c.style = 'exam' AND (CAST(sqlc.narg(only_course) AS bigint) IS NULL OR c.id = sqlc.narg(only_course))
UNION SELECT CAST(l.course_id AS bigint), r.linked_by, r.linked_email, ''
FROM releases l JOIN courses c ON c.id = l.course_id JOIN revisions r ON r.project_id = l.project_id
WHERE r.linked_by <> 0 AND c.style = 'exam' AND (CAST(sqlc.narg(only_course) AS bigint) IS NULL OR c.id = sqlc.narg(only_course))
UNION SELECT CAST(l.course_id AS bigint), s.linked_by, s.created_by, ''
FROM releases l JOIN courses c ON c.id = l.course_id JOIN projects p ON p.id = l.project_id JOIN sources s ON s.id = p.source_id
WHERE c.style = 'exam' AND (CAST(sqlc.narg(only_course) AS bigint) IS NULL OR c.id = sqlc.narg(only_course));

-- name: InsertExamRecord :exec
-- A signed unit result.
INSERT INTO exam_records (person_id, course, course_id, unit, points, total, passed) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: AddRegistration :exec
-- The registration of person @person_id in version @course_id and sitting @sitting, unless they have it.
INSERT INTO registrations (person_id, course_id, sitting, code) VALUES (@person_id, @course_id, @sitting, @code)
ON CONFLICT (person_id, course_id, sitting) DO NOTHING;

-- name: EnsureActor :one
-- The actor of person @person_id, made on first use.
INSERT INTO actors (person_id, name) VALUES (@person_id, @actor) ON CONFLICT (person_id) DO UPDATE SET name = actors.name RETURNING CAST(name AS text);

-- name: FindRegistration :one
SELECT id FROM registrations WHERE person_id = $1 AND course_id = $2 AND sitting = $3;

-- name: HoldRegistration :one
-- Registration $1 with its person's actor, inside the write transaction that goes on to change it: every launch, action,
-- xAPI request and result of it waits its turn.
SELECT r.id, r.person_id, r.course_id, r.sitting, r.code, r.progress, a.name AS actor, a.preferences
FROM registrations r JOIN actors a ON a.person_id = r.person_id WHERE r.id = $1;

-- name: ActiveLaunch :one
SELECT id, session FROM launches WHERE registration_id = $1 AND state = 'active';

-- name: SaveRegistration :exec
UPDATE registrations SET progress = @progress, satisfied_at = CASE WHEN CAST(@satisfied AS boolean) THEN coalesce(satisfied_at, now()) END
WHERE id = @id;

-- name: AddLaunch :one
INSERT INTO launches (registration_id, au_index, mode, state, session) VALUES ($1, $2, $3, 'active', $4) RETURNING id;

-- name: SaveLaunch :exec
-- The session of a launch, over once the session is.
UPDATE launches SET session = @session, state = CASE WHEN CAST(@over AS boolean) THEN 'ended' ELSE state END,
    settled_at = CASE WHEN CAST(@over AS boolean) THEN now() ELSE settled_at END
WHERE id = @id;

-- name: LaunchOf :one
-- Launch @id when it is person @person_id's, with what Guildhall keeps of a generated AU it plays (none for a publisher's).
SELECT l.id, l.registration_id, l.au_index, l.mode, l.state, l.session, r.course_id, r.sitting, c.slug,
    CAST(s.launch_id IS NOT NULL AS boolean) AS generated, s.grants, s.state AS au
FROM launches l JOIN registrations r ON r.id = l.registration_id JOIN courses c ON c.id = r.course_id
LEFT JOIN au_sessions s ON s.launch_id = l.id
WHERE l.id = @id AND r.person_id = @person_id;

-- name: AddStatement :exec
INSERT INTO cmi5_statements (id, registration_id, session, au_index, lms, verb, body, stored_at, context_registration, ref)
VALUES (@id, @registration_id, @session, @au_index, @lms, @verb, @body, @stored_at, @context_registration, @ref);

-- name: AddStatementTerm :exec
INSERT INTO cmi5_statement_terms (statement_id, term, broad) VALUES ($1, $2, $3);

-- name: QueueCopy :exec
-- Puts a new statement in the queue of the copy while that is on.
INSERT INTO lrs_copy_queue (statement_id) SELECT CAST(@id AS text) FROM lrs_copy WHERE enabled;

-- name: AddAttachment :exec
INSERT INTO cmi5_attachments (statement_id, sha2, content_type, content) VALUES ($1, $2, $3, $4);

-- name: FindStatements :many
-- The statements of a reach (registration @reach_id, or Course @reach_slug, or all) that a query asks for (xAPI
-- communication 2.1.3): also those that refer to one its filters find, and so on. Voided is one that a voided statement
-- of the same registration refers to, unless it is itself such a statement.
WITH RECURSIVE reach AS NOT MATERIALIZED (
    SELECT s.id, s.seq, s.registration_id, s.verb, s.body, s.stored_at, s.context_registration, s.ref FROM cmi5_statements s
    WHERE (CAST(sqlc.narg(reach_id) AS bigint) IS NULL OR s.registration_id = sqlc.narg(reach_id))
        AND (CAST(sqlc.narg(reach_slug) AS text) IS NULL OR s.registration_id IN (
            SELECT r.id FROM registrations r JOIN courses c ON c.id = r.course_id WHERE c.slug = sqlc.narg(reach_slug)))
), hit AS (
    SELECT s.id FROM reach s WHERE CAST(@filtered AS boolean)
        AND (CAST(@verb AS text) = '' OR s.verb = @verb) AND (CAST(@registration AS text) = '' OR s.context_registration = @registration)
        AND (CAST(@agent AS text) = '' OR s.id IN (SELECT t.statement_id FROM cmi5_statement_terms t WHERE t.term = @agent AND (NOT t.broad OR CAST(@related_agents AS boolean))))
        AND (CAST(@activity AS text) = '' OR s.id IN (SELECT t.statement_id FROM cmi5_statement_terms t WHERE t.term = @activity AND (NOT t.broad OR CAST(@related_activities AS boolean))))
    UNION
    SELECT s.id FROM hit JOIN reach s ON s.ref = hit.id
)
SELECT s.body FROM reach s
WHERE (NOT CAST(@filtered AS boolean) OR s.id IN (SELECT hit.id FROM hit)) AND (CAST(@id AS text) = '' OR s.id = @id)
    AND CAST(@voided AS boolean) = (s.verb <> 'http://adlnet.gov/expapi/verbs/voided' AND EXISTS (SELECT 1 FROM cmi5_statements v
        WHERE v.ref = s.id AND v.verb = 'http://adlnet.gov/expapi/verbs/voided' AND v.registration_id = s.registration_id))
    AND (NOT CAST(@defined AS boolean) OR s.body LIKE '%"definition"%')
    AND (CAST(sqlc.narg(since) AS timestamptz) IS NULL OR s.stored_at > sqlc.narg(since))
    AND (CAST(sqlc.narg(until) AS timestamptz) IS NULL OR s.stored_at <= sqlc.narg(until))
    AND (CAST(sqlc.narg(after_seq) AS bigint) IS NULL
        OR (CAST(@ascending AS boolean) AND (s.stored_at, s.seq) > (CAST(sqlc.narg(after_at) AS timestamptz), sqlc.narg(after_seq)))
        OR (NOT @ascending AND (s.stored_at, s.seq) < (CAST(sqlc.narg(after_at) AS timestamptz), sqlc.narg(after_seq))))
ORDER BY CASE WHEN @ascending THEN s.stored_at END, CASE WHEN @ascending THEN s.seq END, s.stored_at DESC, s.seq DESC
LIMIT @lim;

-- name: StatementPlace :one
-- Where statement @id is in the order, when it is in the reach.
SELECT s.stored_at, s.seq FROM cmi5_statements s JOIN registrations r ON r.id = s.registration_id JOIN courses c ON c.id = r.course_id
WHERE s.id = @id AND (CAST(sqlc.narg(reach_id) AS bigint) IS NULL OR r.id = sqlc.narg(reach_id)) AND (CAST(sqlc.narg(reach_slug) AS text) IS NULL OR c.slug = sqlc.narg(reach_slug));

-- name: Attachments :many
SELECT sha2, content_type, content FROM cmi5_attachments WHERE statement_id = $1 ORDER BY sha2;

-- name: CourseSlugKnown :one
SELECT EXISTS (SELECT 1 FROM courses WHERE slug = $1);

-- name: AddReader :one
INSERT INTO lrs_readers (name, slug, key, secret_hash) VALUES ($1, $2, $3, $4) RETURNING id;

-- name: ListReaders :many
SELECT id, name, slug, key, created_at, used_at FROM lrs_readers ORDER BY id;

-- name: DeleteReader :one
DELETE FROM lrs_readers WHERE id = $1 RETURNING name;

-- name: ReaderOf :one
SELECT id, slug, used_at FROM lrs_readers WHERE key = $1 AND secret_hash = $2;

-- name: UseReader :exec
UPDATE lrs_readers SET used_at = @now WHERE id = @id;

-- name: GetCopy :one
SELECT c.*, (SELECT count(*) FROM lrs_copy_queue WHERE refused = '') AS waiting, (SELECT count(*) FROM lrs_copy_queue WHERE refused <> '') AS refused,
    CAST(c.enabled AND c.try_at <= CAST(@now AS timestamptz) AS boolean) AS due FROM lrs_copy c;

-- name: SetCopy :exec
UPDATE lrs_copy SET enabled = @enabled, url = @url, key = @key, secret = @secret, failures = 0, problem = '', try_at = @now;

-- name: DropCopyQueue :exec
DELETE FROM lrs_copy_queue;

-- name: CopyDue :many
SELECT s.id, s.body FROM lrs_copy_queue o JOIN cmi5_statements s ON s.id = o.statement_id WHERE o.refused = '' ORDER BY s.stored_at, s.seq LIMIT $1;

-- name: CopySent :exec
DELETE FROM lrs_copy_queue WHERE statement_id = $1;

-- name: CopyWorks :exec
UPDATE lrs_copy SET sent_at = now(), failures = 0, problem = '';

-- name: CopyRefused :exec
UPDATE lrs_copy_queue SET refused = $2 WHERE statement_id = $1;

-- name: CopyFailed :exec
UPDATE lrs_copy SET failures = failures + 1, problem = @problem, try_at = @try_at;

-- name: GetStatement :one
SELECT body FROM cmi5_statements WHERE id = $1;

-- name: GetDocument :one
SELECT content_type, content, updated_at FROM cmi5_documents
WHERE registration_id = $1 AND resource = $2 AND activity = $3 AND agent = $4 AND context_registration = $5 AND doc_id = $6;

-- name: PutDocument :exec
INSERT INTO cmi5_documents (registration_id, resource, activity, agent, context_registration, doc_id, content_type, content, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (registration_id, resource, activity, agent, context_registration, doc_id)
DO UPDATE SET content_type = EXCLUDED.content_type, content = EXCLUDED.content, updated_at = EXCLUDED.updated_at;

-- name: ListPersonStates :many
-- The state document @doc_id of each activity that person @person_id worked on outside an Exam.
SELECT r.course_id, d.activity, d.content FROM registrations r JOIN cmi5_documents d ON d.registration_id = r.id
WHERE r.person_id = @person_id AND r.sitting = 0 AND d.resource = 'activities/state' AND d.doc_id = @doc_id;

-- name: DeleteDocument :exec
DELETE FROM cmi5_documents
WHERE registration_id = $1 AND resource = $2 AND activity = $3 AND agent = $4 AND context_registration = $5 AND doc_id = $6;

-- name: ListDocuments :many
SELECT doc_id FROM cmi5_documents
WHERE registration_id = $1 AND resource = $2 AND activity = $3 AND agent = $4 AND context_registration = $5 AND updated_at > $6 ORDER BY doc_id;

-- name: PersonStatements :many
-- The statements of person @person_id's registrations of version @course_id in the order they were stored: of AUs only
-- when @aus, an In list, is given.
SELECT s.id, s.au_index, s.lms, s.verb, s.session, s.body, s.stored_at, r.sitting, r.code
FROM cmi5_statements s JOIN registrations r ON r.id = s.registration_id
WHERE r.person_id = @person_id AND r.course_id = @course_id
    AND (CAST(sqlc.narg(aus) AS text) IS NULL OR strpos(sqlc.narg(aus), '//' || CAST(s.au_index AS text) || '//') > 0) ORDER BY s.seq;

-- name: AddAUSession :exec
INSERT INTO au_sessions (launch_id, grants) VALUES (@launch_id, @grants);

-- name: SaveAUSession :exec
UPDATE au_sessions SET state = @state, score = sqlc.narg(score) WHERE launch_id = @launch_id;

-- name: PersonLaunch :one
-- Launch $1 when it is person $2's.
SELECT l.id, l.au_index, l.mode, l.state, r.course_id
FROM launches l JOIN registrations r ON r.id = l.registration_id
WHERE l.id = $1 AND r.person_id = $2;

-- name: AddDelivery :exec
INSERT INTO deliveries (launch_id, host, login, grants, handoff_hash, handoff_expires_at)
VALUES (@launch_id, @host, @login, @grants, @handoff_hash, @handoff_expires_at);

-- name: Delivery :one
-- The delivery on host, found by its handoff or its lease digest, with its launch, registration and Course.
SELECT d.launch_id, d.host, d.login, d.grants, CAST(d.ended_at IS NOT NULL AS boolean) AS ended, CAST(d.handoff_expires_at < CAST(@now AS timestamptz) AS boolean) AS handoff_expired, CAST(d.redeemed_at IS NOT NULL AS boolean) AS redeemed,
    l.state, l.au_index, l.registration_id, r.person_id, r.course_id, r.sitting, c.slug
FROM deliveries d JOIN launches l ON l.id = d.launch_id
JOIN registrations r ON r.id = l.registration_id JOIN courses c ON c.id = r.course_id
WHERE d.host = @host AND (d.handoff_hash = sqlc.narg(handoff_hash) OR d.lease_hash = sqlc.narg(lease_hash));

-- name: RedeemHandoff :execrows
-- Trades the handoff for the lease once, while it is unexpired and the delivery has not ended.
UPDATE deliveries SET redeemed_at = @now, lease_hash = @lease_hash
WHERE launch_id = @launch_id AND handoff_hash = @handoff_hash AND redeemed_at IS NULL AND ended_at IS NULL AND handoff_expires_at >= @now;

-- name: EndDelivery :exec
UPDATE deliveries SET ended_at = now() WHERE launch_id = $1 AND ended_at IS NULL;

-- name: OtherVersions :many
-- Every other version of the Course slug that has a package.
SELECT c.id FROM courses c JOIN course_packages p ON p.course_id = c.id WHERE c.slug = $1 AND c.id <> $2;

-- name: RecordAuditEvent :exec
INSERT INTO audit_events (at, last_at, action, principal, target, outcome, correlation, owner_id, ludus_range_id, reason)
VALUES (now(), now(), $1, $2, $3, $4, $5, $6, $7, $8);

-- name: CountRefusal :execrows
-- The same refusal again since the given time is one more of the event there is.
UPDATE audit_events SET times = times + 1, last_at = now() WHERE id = (
    SELECT max(e.id) FROM audit_events e WHERE e.outcome = 'denied' AND e.action = @action AND e.principal = @principal
        AND e.target = @target AND e.reason = @reason AND e.at > @since);

-- name: CountRepeat :execrows
-- What a person does again and again, any account and as fast as it likes, is one more of the event there is since the given
-- time, whichever launch it is of: the launches have rows of their own.
UPDATE audit_events SET times = times + 1, last_at = now() WHERE id = (
    SELECT max(e.id) FROM audit_events e WHERE e.action IN ('login', 'login.oidc', 'logout', 'course.launch', 'course.handoff', 'audit.read') AND e.action = @action AND e.principal = @principal
        AND e.outcome = 'ok' AND e.at > @since);

-- name: DropAuditEvents :exec
-- Once more than keep events of what was done exist, the oldest of whoever has the most go: whatever one account does in a
-- loop, it pushes out its own.
DELETE FROM audit_events WHERE id IN (SELECT e.id FROM audit_events e WHERE e.outcome <> 'denied' AND e.principal = (
        SELECT m.principal FROM audit_events m WHERE m.outcome <> 'denied' GROUP BY m.principal ORDER BY count(*) DESC, m.principal LIMIT 1)
    ORDER BY e.id LIMIT @over);

-- name: AuditDone :one
SELECT count(*) FROM audit_events WHERE outcome <> 'denied';

-- name: DropRefusals :exec
-- The same for refusals, which have a number of their own, so that they never push out what was done.
DELETE FROM audit_events WHERE outcome = 'denied' AND id <= (
    SELECT e.id FROM audit_events e WHERE e.outcome = 'denied' ORDER BY e.id DESC LIMIT 1 OFFSET @keep);

-- name: AuditEvents :many
-- Newest first, before the cursor, each filter applying when set. An action ending in "." is a prefix, or the whole. A person's email
-- also finds what their API keys did, and a time finds a counted refusal from its first to its last.
SELECT id, at, action, principal, target, outcome, correlation, owner_id, ludus_range_id, reason, times, last_at FROM audit_events
WHERE (CAST(sqlc.narg(before) AS bigint) IS NULL OR id < sqlc.narg(before))
  AND (CAST(sqlc.narg(action) AS text) IS NULL OR action = sqlc.narg(action)
       OR (sqlc.narg(action) LIKE '%.' AND strpos(action || '.', sqlc.narg(action)) = 1))
  AND (CAST(sqlc.narg(principal) AS text) IS NULL OR lower(principal) IN (sqlc.narg(principal), sqlc.narg(principal) || ' (api key)'))
  AND (CAST(sqlc.narg(target) AS text) IS NULL OR target = sqlc.narg(target))
  AND (CAST(sqlc.narg(outcome) AS text) IS NULL OR outcome = sqlc.narg(outcome))
  AND (CAST(sqlc.narg(correlation) AS text) IS NULL OR correlation = sqlc.narg(correlation))
  AND (CAST(sqlc.narg(since) AS timestamptz) IS NULL OR last_at >= sqlc.narg(since))
  AND (CAST(sqlc.narg(until) AS timestamptz) IS NULL OR at < sqlc.narg(until))
ORDER BY id DESC
LIMIT @lim;

-- name: AuditSpan :many
-- The first and last event there is.
SELECT CAST(min(id) AS bigint) AS first, CAST(max(id) AS bigint) AS last FROM audit_events HAVING count(*) > 0;

-- name: AuditRange :many
-- The events of a span of ids, for a search, which reads them all: each condition here costs a million times.
SELECT * FROM audit_events WHERE id > @after AND id <= @upto AND last_at >= @since AND at < @until
  AND (CAST(@target AS text) = '' OR target = @target) AND (CAST(@correlation AS text) = '' OR correlation = @correlation)
ORDER BY id DESC;

-- name: AuditPrincipals :many
SELECT DISTINCT principal FROM audit_events;

-- name: AuditActions :many
SELECT DISTINCT action FROM audit_events;

-- name: FirstAuditEvent :many
SELECT at FROM audit_events ORDER BY id LIMIT 1;

-- name: AuditHolds :many
-- An event with a word, in lower case, in what no list of names has: its target, reason, request or Range in Ludus.
SELECT id FROM audit_events
WHERE strpos(lower(target), @word) > 0 OR strpos(lower(reason), @word) > 0 OR strpos(lower(correlation), @word) > 0 OR strpos(lower(ludus_range_id), @word) > 0
LIMIT 1;

-- name: AuditNames :many
-- What the targets and reasons of the audit are called now: a person by their number and their email, content by its number
-- and its folder.
SELECT CAST('person:' || CAST(id AS text) AS text) AS target, CAST(CASE WHEN name <> '' THEN name ELSE email END AS text) AS name FROM people
UNION ALL SELECT 'person:' || email, name FROM people WHERE name <> ''
UNION ALL SELECT 'class:' || CAST(id AS text), name FROM classes
UNION ALL SELECT 'organization:' || CAST(id AS text), name FROM organizations
UNION ALL SELECT 'role:' || CAST(id AS text), name FROM work_roles
UNION ALL SELECT 'scenario:' || CAST(id AS text), name FROM scenarios
UNION ALL SELECT 'simulation:' || CAST(id AS text), name FROM simulations
UNION ALL SELECT 'lms:' || CAST(id AS text), name FROM lms
UNION ALL SELECT 'project:' || CAST(id AS text), slug FROM projects
UNION ALL SELECT 'release:' || CAST(r.id AS text), p.slug || ' ' || CAST(r.number AS text) FROM releases r JOIN projects p ON p.id = r.project_id
UNION ALL SELECT 'blueprint:' || CAST(id AS text), name || ' ' || version FROM blueprints
UNION ALL SELECT 'blueprint:' || b.slug, b.name FROM blueprints b WHERE b.id = (SELECT max(x.id) FROM blueprints x WHERE x.slug = b.slug)
UNION ALL SELECT 'course:' || CAST(id AS text), title || ' ' || CAST(version AS text) FROM courses
UNION ALL SELECT 'course:' || c.slug, c.title FROM courses c WHERE c.id = (SELECT max(x.id) FROM courses x WHERE x.slug = c.slug);

-- name: LMSRefusals :many
-- Why launches of each LMS (lms:<id>) were refused, each reason once, the last first.
SELECT target, reason, CAST(max(last_at) AS timestamptz) AS at FROM audit_events WHERE action = 'lms.launch_refused' GROUP BY target, reason ORDER BY 3 DESC;

-- name: OldestAuditEvent :one
-- Of what was done: refusals can reach back less far.
SELECT at FROM audit_events WHERE outcome <> 'denied' ORDER BY id LIMIT 1;

-- name: ListVersionPasses :many
-- Each committed pass of a Range Unit on an exact Course version, outside Exams: the first graded passing Attempt of
-- each person, version and unit; of some people (db.Who).
SELECT person_id, CAST(course_id AS bigint) AS course_id, unit, CAST(min(graded_at) AS timestamptz) AS at FROM attempts
WHERE simulation_id=0 AND passed AND graded_at IS NOT NULL AND assignment_id IS NULL AND course_id IS NOT NULL
    AND person_id BETWEEN CAST(@from_person AS bigint) AND CAST(@to_person AS bigint)
GROUP BY person_id, course_id, unit;

-- name: ListRegistrationStandings :many
-- Each registration of some people (db.Who) with how far it is.
SELECT id, person_id, course_id, sitting, progress, satisfied_at FROM registrations
WHERE person_id BETWEEN CAST(@from_person AS bigint) AND CAST(@to_person AS bigint);

-- name: ListManifests :many
-- The frozen package manifests of versions @ids, an In list.
SELECT course_id, manifest FROM course_packages WHERE strpos(@ids, '//' || CAST(course_id AS text) || '//') > 0;

-- name: VersionSessions :many
-- When each session of Course version $1 began, and ended.
SELECT l.created_at, l.settled_at, l.state FROM launches l JOIN registrations g ON g.id = l.registration_id
WHERE g.course_id = $1;

-- name: VersionScores :many
-- Each Range Unit of Course version $1: its graded Attempts, ordinary and in Exam sittings, and the best points of one.
SELECT unit, CAST(count(*) AS integer) AS attempts, CAST(max(points) AS integer) AS best, CAST(max(total) AS integer) AS total FROM attempts
WHERE simulation_id=0 AND course_id = $1 AND graded_at IS NOT NULL AND NOT given_back GROUP BY unit ORDER BY unit;

-- name: CountAnswer :exec
-- At most @most different wrong answers of one registration to one question are kept, so that nobody fills the database
-- by typing; one kept already still counts up, and a right one is always kept.
INSERT INTO question_answers (registration_id, unit, question, response, correct)
SELECT CAST(@registration_id AS bigint), CAST(@unit AS text), CAST(@question AS text), CAST(@response AS text), CAST(@correct AS boolean)
WHERE CAST(@correct AS boolean) OR (SELECT count(*) FROM question_answers a WHERE a.registration_id = CAST(@registration_id AS bigint)
    AND a.unit = CAST(@unit AS text) AND a.question = CAST(@question AS text) AND NOT a.correct AND a.response <> CAST(@response AS text)) < CAST(@most AS bigint)
ON CONFLICT (registration_id, unit, question, response) DO UPDATE SET times = question_answers.times + 1, last_at = now();

-- name: WrongAnswers :many
-- What people answered wrongly in any release of the Course $1, by question, the answer most of them gave first.
SELECT a.unit, a.question, a.response, CAST(count(DISTINCT g.person_id) AS integer) AS people, CAST(sum(a.times) AS integer) AS times
FROM question_answers a JOIN registrations g ON g.id = a.registration_id JOIN courses c ON c.id = g.course_id
WHERE c.slug = $1 AND NOT a.correct
GROUP BY a.unit, a.question, a.response ORDER BY a.unit, a.question, people DESC, times DESC, a.response;

-- name: VersionAnswers :many
-- Who answered each question of Course version $1, and whether ever rightly. An Exam's count once it is signed off.
SELECT g.person_id, a.unit, a.question, CAST(max(CASE WHEN a.correct THEN 1 ELSE 0 END) AS integer) AS got
FROM question_answers a JOIN registrations g ON g.id = a.registration_id
WHERE g.course_id = $1 AND (g.sitting = 0 OR EXISTS (SELECT 1 FROM exam_takes t WHERE t.assignment_id = g.sitting AND t.person_id = g.person_id AND t.result <> ''))
GROUP BY g.person_id, a.unit, a.question;

-- name: VersionResults :many
-- The Check results of each graded Attempt on Course version $1. An Exam's count once it is signed off; exam is whether
-- the version is one, whose Attempts are all in a sitting.
SELECT a.person_id, a.unit, a.results FROM attempts a
WHERE a.simulation_id=0 AND a.course_id = sqlc.arg(course_id) AND a.graded_at IS NOT NULL AND NOT a.given_back AND (a.assignment_id IS NULL AND NOT CAST(sqlc.arg(exam) AS boolean)
    OR EXISTS (SELECT 1 FROM exam_takes t WHERE t.assignment_id = a.assignment_id AND t.person_id = a.person_id AND t.result <> ''));

-- name: VersionQuizScores :many
-- Each generated quiz AU of Course version $1: the submissions, and the best scaled score of one.
SELECT l.au_index, CAST(count(*) AS integer) AS submissions, CAST(max(s.score) AS double precision) AS best
FROM au_sessions s JOIN launches l ON l.id = s.launch_id JOIN registrations g ON g.id = l.registration_id
WHERE g.course_id = $1 AND s.score IS NOT NULL GROUP BY l.au_index ORDER BY l.au_index;

-- name: PersonQuizScores :many
-- Person $2's submissions of each generated quiz AU of Course version $1 in sitting $3 (0 outside an Exam), and the
-- best scaled score of one.
SELECT l.au_index, CAST(count(*) AS integer) AS submissions, CAST(max(s.score) AS double precision) AS best
FROM au_sessions s JOIN launches l ON l.id = s.launch_id JOIN registrations g ON g.id = l.registration_id
WHERE g.course_id = $1 AND g.person_id = $2 AND g.sitting = $3 AND s.score IS NOT NULL GROUP BY l.au_index ORDER BY l.au_index;

-- name: PersonVersionLaunches :many
-- Person $1's launches in Course version $2, with the Attempt bound to each and its cmi5 session.
SELECT l.id, l.au_index, l.mode, l.state, l.created_at, l.settled_at, g.sitting,
    CAST(coalesce((SELECT a.id FROM attempts a WHERE a.launch_id = l.id ORDER BY a.id LIMIT 1), 0) AS bigint) AS attempt_id, l.session
FROM launches l JOIN registrations g ON g.id = l.registration_id
WHERE g.person_id = $1 AND g.course_id = $2 ORDER BY l.id;

-- name: PersonVersionAttempts :many
-- Person $1's Attempts at Course version $2: never the answers or results.
SELECT id, unit, created_at, graded_at, given_back, points, total, passed, CAST(coalesce(launch_id, 0) AS bigint) AS launch_id, CAST(coalesce(assignment_id, 0) AS bigint) AS assignment_id
FROM attempts WHERE simulation_id=0 AND person_id = $1 AND course_id = $2 ORDER BY id;

-- name: ListVersionActivity :many
-- Each person's work on each Course version: Attempts at it, launches of its Range Units and launches of its AUs, with
-- how many Attempts that count and when last, by sitting: an Exam's work is its sitting's (the Assignment it is sat through), 0 for
-- ordinary learning; of some people (db.Who).
SELECT CAST(x.person_id AS bigint) AS person_id, CAST(x.course_id AS bigint) AS course_id, CAST(x.sitting AS bigint) AS sitting, CAST(sum(x.attempts) AS integer) AS attempts, CAST(max(x.at) AS timestamptz) AS last_at FROM (
    SELECT person_id, course_id, coalesce(assignment_id, 0) AS sitting, CASE WHEN given_back THEN 0 ELSE 1 END AS attempts, created_at AS at FROM attempts WHERE simulation_id=0
    UNION ALL SELECT person_id, course_id, 0, 0, launched_at FROM course_version_launches
    UNION ALL SELECT person_id, course_id, 0, 0, started_at FROM course_starts
    UNION ALL SELECT g.person_id, g.course_id, g.sitting, 0, coalesce(l.settled_at, l.created_at) FROM launches l
        JOIN registrations g ON g.id = l.registration_id
) x WHERE x.person_id BETWEEN CAST(@from_person AS bigint) AND CAST(@to_person AS bigint)
GROUP BY x.person_id, x.course_id, x.sitting;

-- name: ListTries :many
-- How often each person missed a unit since they last passed it, on any version of the Course.
SELECT a.person_id, a.course, a.unit, CAST(count(*) AS integer) AS tries FROM attempts a
WHERE a.simulation_id=0 AND NOT a.passed AND NOT a.given_back AND a.graded_at IS NOT NULL
AND NOT EXISTS (SELECT 1 FROM attempts b WHERE b.person_id=a.person_id AND b.course=a.course AND b.unit=a.unit AND b.passed AND NOT b.given_back AND b.id>a.id)
GROUP BY a.person_id, a.course, a.unit;

-- name: Ready :one
-- Readiness: the database answers.
SELECT CAST(1 AS integer) AS ready;

-- name: PersonRecords :one
-- What removing person person_id would take with it: their learning records. Any of them keeps the person: records stay
-- until an Admin erases the person, and Disable is how to offboard.
SELECT
    (SELECT count(*) FROM attempts a WHERE a.person_id = CAST(@person_id AS bigint)) AS attempts,
    (SELECT count(*) FROM exam_records r WHERE r.person_id = CAST(@person_id AS bigint)) AS exam_records,
    (SELECT count(*) FROM exam_takes t WHERE t.person_id = CAST(@person_id AS bigint) AND t.result <> '') AS reviews,
    (SELECT count(*) FROM registrations g WHERE g.person_id = CAST(@person_id AS bigint)) AS registrations,
    (SELECT count(*) FROM launches l WHERE l.registration_id IN (SELECT g.id FROM registrations g WHERE g.person_id = CAST(@person_id AS bigint))) AS launches,
    EXISTS (SELECT 1 FROM actors x WHERE x.person_id = CAST(@person_id AS bigint)) AS actor;

-- name: KeepPerson :exec
-- A removal refused because the person has records: they stay, disabled.
UPDATE people SET deleting = false WHERE id = $1;

-- name: ExportAttempts :many
-- The Attempts of an Admin's results export that pass the filters, in id order.
SELECT a.id, a.person_id, a.course, a.course_id, v.version, a.unit, a.assignment_id, a.points, a.total, a.passed, a.graded_at, a.created_at
FROM attempts a JOIN courses v ON v.id = a.course_id
WHERE a.simulation_id=0 AND NOT a.given_back AND (CAST(sqlc.narg(person_id) AS bigint) IS NULL OR a.person_id = sqlc.narg(person_id))
    AND (CAST(sqlc.narg(course_id) AS bigint) IS NULL OR a.course_id = sqlc.narg(course_id))
    AND (CAST(sqlc.narg(slug) AS text) IS NULL OR a.course = sqlc.narg(slug))
    AND (CAST(sqlc.narg(since) AS timestamptz) IS NULL OR a.created_at >= sqlc.narg(since))
    AND (CAST(sqlc.narg(until) AS timestamptz) IS NULL OR a.created_at < sqlc.narg(until))
ORDER BY a.id;

-- name: ExportExamRecords :many
-- The signed Exam records of a results export, as ExportAttempts.
SELECT r.id, r.person_id, r.course, r.course_id, v.version, r.unit, r.points, r.total, r.passed, r.decided_at
FROM exam_records r JOIN courses v ON v.id = r.course_id
WHERE (CAST(sqlc.narg(person_id) AS bigint) IS NULL OR r.person_id = sqlc.narg(person_id))
    AND (CAST(sqlc.narg(course_id) AS bigint) IS NULL OR r.course_id = sqlc.narg(course_id))
    AND (CAST(sqlc.narg(slug) AS text) IS NULL OR r.course = sqlc.narg(slug))
    AND (CAST(sqlc.narg(since) AS timestamptz) IS NULL OR r.decided_at >= sqlc.narg(since))
    AND (CAST(sqlc.narg(until) AS timestamptz) IS NULL OR r.decided_at < sqlc.narg(until))
ORDER BY r.id;

-- name: ExportStandings :many
-- The standings of a results export: each registration with whether its Course is satisfied and how far its AUs are, by
-- when anything last happened in it.
SELECT g.id, g.person_id, v.slug, g.course_id, v.version, CAST(g.code AS text) AS code, g.sitting, g.progress, g.satisfied_at, CAST(s.at AS timestamptz) AS at
FROM registrations g JOIN courses v ON v.id = g.course_id
    JOIN (SELECT registration_id, max(stored_at) AS at FROM cmi5_statements GROUP BY registration_id) s ON s.registration_id = g.id
WHERE (CAST(sqlc.narg(person_id) AS bigint) IS NULL OR g.person_id = sqlc.narg(person_id))
    AND (CAST(sqlc.narg(course_id) AS bigint) IS NULL OR g.course_id = sqlc.narg(course_id))
    AND (CAST(sqlc.narg(slug) AS text) IS NULL OR v.slug = sqlc.narg(slug))
    AND (CAST(sqlc.narg(since) AS timestamptz) IS NULL OR s.at >= sqlc.narg(since))
    AND (CAST(sqlc.narg(until) AS timestamptz) IS NULL OR s.at < sqlc.narg(until))
ORDER BY g.id;

-- name: PersonExportVersions :many
-- The Course versions person person_id has a registration of, in id order.
SELECT DISTINCT course_id FROM registrations WHERE person_id = CAST(@person_id AS bigint) ORDER BY course_id;

-- name: DeleteExpiredRecordExports :exec
DELETE FROM record_exports WHERE expires_at <= @now;

-- name: AddRecordExport :one
INSERT INTO record_exports (kind, filters, counts, total, expires_at) VALUES ($1, $2, $3, $4, $5)
RETURNING id, created_at, expires_at;

-- name: AddRecordExportItem :exec
INSERT INTO record_export_items (export_id, seq, body) VALUES ($1, $2, $3);

-- name: GetRecordExport :one
-- An export still kept.
SELECT id, kind, filters, counts, total, created_at, expires_at FROM record_exports WHERE id = @id AND expires_at > @now;

-- name: ListRecordExports :many
-- The exports still served, the newest first.
SELECT id, kind, filters, counts, total, created_at, expires_at FROM record_exports WHERE expires_at > @now ORDER BY id DESC;

-- name: RecordExportItems :many
-- The items of export export_id after seq after, at most lim, in order.
SELECT seq, body FROM record_export_items WHERE export_id = CAST(@export_id AS bigint) AND seq > CAST(@after AS integer) ORDER BY seq LIMIT CAST(@lim AS integer);

-- name: ExportActors :many
-- The identity map of the records exports: each person's ID, email and player actor name ('' when they
-- have none), after id after, one person's only when person_id is given.
SELECT p.id, p.email, CAST(coalesce(CAST(a.name AS text), '') AS text) AS actor, p.disabled
FROM people p LEFT JOIN actors a ON a.person_id = p.id
WHERE p.id > CAST(@after AS bigint) AND (CAST(sqlc.narg(person_id) AS bigint) IS NULL OR p.id = sqlc.narg(person_id))
ORDER BY p.id LIMIT CAST(@lim AS integer);

-- name: CreateCampaign :one
-- A Campaign: an Assignment of kind campaign, with its own title and goal and no slug.
INSERT INTO assignments (kind, slug, title, goal, opens_on, closes_on, due_on, created_by)
VALUES ('campaign', '', @title, @goal, @opens_on, @closes_on, @due_on, @created_by) RETURNING id;

-- name: UpdateCampaign :execrows
UPDATE assignments SET title = @title, goal = @goal, opens_on = @opens_on, closes_on = @closes_on, due_on = @due_on WHERE id = @id AND kind = 'campaign';

-- name: CampaignHas :one
-- What a change of a Campaign asks: its Class, 0 when it was deleted, and whether anyone completed it.
SELECT CAST(coalesce((SELECT max(ac.class_id) FROM assignment_classes ac WHERE ac.assignment_id = @id), 0) AS bigint) AS class_id,
    CAST(EXISTS (SELECT 1 FROM campaign_receipts r WHERE r.assignment_id = @id) AS boolean) AS completed;

-- name: AddCampaignCourse :exec
INSERT INTO campaign_courses (assignment_id, position, slug, course_id) VALUES ($1, $2, $3, $4);

-- name: ListCampaignCourses :many
-- The Courses of every Campaign, in order, for the Assignments page.
SELECT * FROM campaign_courses ORDER BY assignment_id, position;

-- name: CampaignCourseSlugs :many
SELECT slug FROM campaign_courses WHERE assignment_id = $1 ORDER BY position;

-- name: GetCampaignRubric :one
SELECT rubric FROM campaign_rubrics WHERE assignment_id = $1;

-- name: AttachCampaignRubric :execrows
INSERT INTO campaign_rubrics (assignment_id, rubric) VALUES ($1, $2) ON CONFLICT (assignment_id) DO NOTHING;

-- name: CampaignReviewAccess :one
-- One Class owns a Campaign. A reviewer cannot be a learner on the same roster.
SELECT (CAST(@admin AS boolean) OR EXISTS (
    SELECT 1 FROM class_instructors ci WHERE ci.class_id = ac.class_id AND ci.person_id = @viewer
)) AND NOT EXISTS (
    SELECT 1 FROM class_people cp WHERE cp.class_id = ac.class_id AND cp.person_id = @viewer
) AS permitted
FROM assignment_classes ac JOIN assignments a ON a.id = ac.assignment_id
WHERE a.id = @assignment_id AND a.kind = 'campaign';

-- name: CampaignRosterAssignment :one
SELECT a.* FROM assignments a
JOIN assignment_classes ac ON ac.assignment_id = a.id
JOIN class_people cp ON cp.class_id = ac.class_id
JOIN people p ON p.id = cp.person_id
WHERE a.id = @assignment_id AND a.kind = 'campaign' AND p.id = @person_id
  AND NOT (p.disabled OR p.deleting OR p.erasing);

-- name: ClassPortfolioMarks :many
-- Apply CampaignReviewAccess to the whole Class in one read. Only current learners
-- with a submission count. A mark can exist before the learner submits.
SELECT cp.assignment_id, cp.person_id, cp.mark
FROM assignment_classes ac
JOIN campaign_portfolios cp ON cp.assignment_id = ac.assignment_id
JOIN class_people m ON m.class_id = ac.class_id AND m.person_id = cp.person_id
WHERE ac.class_id = @class_id AND cp.submission <> ''
AND (CAST(@admin AS boolean) OR EXISTS (
    SELECT 1 FROM class_instructors ci WHERE ci.class_id = ac.class_id AND ci.person_id = @viewer
)) AND NOT EXISTS (
    SELECT 1 FROM class_people p WHERE p.class_id = ac.class_id AND p.person_id = @viewer
);

-- name: GetCampaignPortfolio :one
SELECT revision, submission, mark, previous_mark, shared_feedback FROM campaign_portfolios WHERE assignment_id = $1 AND person_id = $2;

-- name: SaveCampaignPortfolio :exec
-- The caller checks the shared revision in the same write transaction.
INSERT INTO campaign_portfolios (assignment_id, person_id, revision, submission, mark, previous_mark, shared_feedback, released_at)
VALUES (@assignment_id, @person_id, 1, @submission, @mark, 'null', @shared_feedback, @released_at)
ON CONFLICT (assignment_id, person_id) DO UPDATE SET
    revision = campaign_portfolios.revision + 1, submission = excluded.submission, mark = excluded.mark,
    shared_feedback = excluded.shared_feedback, released_at = excluded.released_at,
    previous_mark = CASE WHEN excluded.mark = 'null' AND campaign_portfolios.mark <> 'null'
                         THEN campaign_portfolios.mark ELSE campaign_portfolios.previous_mark END;

-- name: CampaignCoursesOf :many
-- Recheck membership with its stay in the Class, which the launch grant names. A Campaign has one Class.
SELECT cc.assignment_id, cc.position, cc.slug, cp.id AS stay
FROM campaign_courses cc JOIN assignment_classes ac ON ac.assignment_id = cc.assignment_id
JOIN class_people cp ON cp.class_id = ac.class_id AND cp.person_id = @person_id
WHERE strpos(@ids, '//' || CAST(cc.assignment_id AS text) || '//') > 0 ORDER BY cc.assignment_id, cc.position;

-- name: MarkDestroyAttempt :execrows
-- A forced delete may go to Ludus now; committed before the call.
UPDATE ranges SET destroy_attempted_at = @at WHERE id = @id AND state = 'destroying';

-- name: ClearDestroyAttempt :exec
-- Ludus answered the delete with a refusal, or it was never written: nothing of it can still be running.
UPDATE ranges SET destroy_attempted_at = NULL WHERE id = $1;

-- name: CampaignOpensOf :many
-- The openings recorded for person_id in Campaigns ids.
SELECT assignment_id, position, prereqs FROM campaign_opens
WHERE person_id = @person_id AND strpos(@ids, '//' || CAST(assignment_id AS text) || '//') > 0;

-- name: RecordCampaignOpen :exec
-- The Course at position of a Campaign opened to the person with the Courses before it passed on versions prereqs.
INSERT INTO campaign_opens (person_id, assignment_id, position, prereqs) VALUES (@person_id, @assignment_id, @position, @prereqs)
ON CONFLICT DO NOTHING;

-- name: ListCampaignOpens :many
-- Every opening recorded in every Campaign, for staff's roster and Class grid, which record none.
SELECT person_id, assignment_id, position, prereqs FROM campaign_opens;

-- name: AddCampaignReceipt :one
-- Person person_id completed Campaign assignment_id, while it reaches them through its Class. No row when it does not,
-- or the receipt is kept already. The Course versions go to AddCampaignReceiptCourse.
INSERT INTO campaign_receipts (person_id, assignment_id, title)
SELECT cp.person_id, a.id, a.title FROM assignments a JOIN assignment_classes ac ON ac.assignment_id = a.id JOIN class_people cp ON cp.class_id = ac.class_id
WHERE a.id = @assignment_id AND a.kind = 'campaign' AND cp.person_id = @person_id
ON CONFLICT (person_id, assignment_id) DO NOTHING RETURNING id;

-- name: AddCampaignReceiptCourse :exec
INSERT INTO campaign_receipt_courses (receipt_id, position, slug, course_id) VALUES ($1, $2, $3, $4);

-- name: ListCampaignReceipts :many
-- Every receipt kept, or one person's when person_id is given, a row for each Course of it in order.
SELECT r.id, r.person_id, r.assignment_id, r.completed_at, rc.slug, rc.course_id, CAST(coalesce(c.version, 0) AS integer) AS version
FROM campaign_receipts r JOIN campaign_receipt_courses rc ON rc.receipt_id = r.id LEFT JOIN courses c ON c.id = rc.course_id
WHERE CAST(sqlc.narg(person_id) AS bigint) IS NULL OR r.person_id = sqlc.narg(person_id)
ORDER BY r.id, rc.position;

-- name: ExportCampaignReceipts :many
-- The Campaign receipts of a results export, by when each was kept, as ListCampaignReceipts gives them; a Course or
-- version filter keeps the receipts that name it.
SELECT r.id, r.person_id, r.assignment_id, r.completed_at, rc.slug, rc.course_id, CAST(coalesce(c.version, 0) AS integer) AS version
FROM campaign_receipts r JOIN campaign_receipt_courses rc ON rc.receipt_id = r.id LEFT JOIN courses c ON c.id = rc.course_id
WHERE (CAST(sqlc.narg(person_id) AS bigint) IS NULL OR r.person_id = sqlc.narg(person_id))
    AND EXISTS (SELECT 1 FROM campaign_receipt_courses x WHERE x.receipt_id = r.id
        AND (CAST(sqlc.narg(course_id) AS bigint) IS NULL OR x.course_id = sqlc.narg(course_id))
        AND (CAST(sqlc.narg(slug) AS text) IS NULL OR x.slug = sqlc.narg(slug)))
    AND (CAST(sqlc.narg(since) AS timestamptz) IS NULL OR r.completed_at >= sqlc.narg(since))
    AND (CAST(sqlc.narg(until) AS timestamptz) IS NULL OR r.completed_at < sqlc.narg(until))
ORDER BY r.id, rc.position;

-- name: ClassMemberIDs :many
SELECT p.id FROM class_people cp JOIN people p ON p.id = cp.person_id WHERE cp.class_id = $1 AND NOT p.deleting ORDER BY p.id;


-- Deliveries and generated AUs in progress with the grants their person had, for endLostDeliveries in grants.go.
-- name: LiveGrants :many
SELECT l.id, r.person_id, p.is_admin, p.is_instructor, p.disabled, CAST(EXISTS (SELECT 1 FROM lms WHERE lms.id = p.lms_id AND lms.enabled) AS boolean) AS lms_on, c.slug, c.style, c.status, d.grants AS delivery_grants, CAST(d.launch_id IS NOT NULL AND d.ended_at IS NULL AS boolean) AS delivered, s.grants
FROM launches l JOIN registrations r ON r.id = l.registration_id JOIN courses c ON c.id = r.course_id JOIN people p ON p.id = r.person_id
LEFT JOIN deliveries d ON d.launch_id = l.id LEFT JOIN au_sessions s ON s.launch_id = l.id
WHERE l.state = 'active' AND (d.launch_id IS NOT NULL AND d.ended_at IS NULL OR s.grants <> '[]');

-- name: LiveReach :many
-- The Assignments that reach the people of LiveGrants, with the stay in a Class through which each does (0 by name), and
-- whether an Instructor ended their Exam through it. One that reaches a person through two Classes is there twice.
WITH live AS (
    SELECT r.person_id FROM launches l JOIN registrations r ON r.id = l.registration_id
    LEFT JOIN deliveries d ON d.launch_id = l.id LEFT JOIN au_sessions s ON s.launch_id = l.id
    WHERE l.state = 'active' AND (d.launch_id IS NOT NULL AND d.ended_at IS NULL OR s.grants <> '[]')
), reach AS (
    SELECT ap.person_id, ap.assignment_id, CAST(0 AS bigint) AS stay FROM assignment_people ap WHERE ap.person_id IN (SELECT person_id FROM live)
    UNION
    SELECT cp.person_id, ac.assignment_id, cp.id FROM class_people cp JOIN assignment_classes ac ON ac.class_id = cp.class_id WHERE cp.person_id IN (SELECT person_id FROM live)
)
SELECT x.person_id, CAST(x.stay AS bigint) AS stay, a.id, a.kind, a.slug, a.opens_on, a.closes_on, CAST(e.ended_at IS NOT NULL AS boolean) AS ended
FROM reach x JOIN assignments a ON a.id = x.assignment_id LEFT JOIN exam_takes e ON e.assignment_id = a.id AND e.person_id = x.person_id;

-- name: DropGrants :exec
UPDATE au_sessions SET grants = '[]' WHERE launch_id = $1;

-- name: AddJob :exec
-- Asks for a job now, again when it is there: from its first attempt, and work under way does not end the new ask.
INSERT INTO jobs (kind, target, run_at) VALUES ($1, $2, @now)
ON CONFLICT (kind, target) DO UPDATE SET asked = jobs.asked + 1, run_at = EXCLUDED.run_at, attempts = 0, error = '';

-- name: DueJobs :many
SELECT * FROM jobs WHERE run_at <= @now ORDER BY run_at, target;

-- name: NextJob :one
-- When the next job is due that is not due by now.
SELECT run_at FROM jobs WHERE run_at > @now ORDER BY run_at LIMIT 1;

-- name: ListJobs :many
SELECT * FROM jobs ORDER BY run_at, target;

-- name: EndJob :execrows
DELETE FROM jobs WHERE kind = $1 AND target = $2 AND asked = $3;

-- name: PutOffJob :execrows
UPDATE jobs SET run_at = @run_at, attempts = @attempts, error = @error WHERE kind = @kind AND target = @target AND asked = @asked;

-- name: CountUngraded :one
-- Ungraded Attempts, those of them without a grade job, which was given up, the oldest, and those given back after @back_after.
SELECT count(*) AS waiting, count(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM jobs WHERE kind = 'grade' AND target = attempts.id)) AS failed,
    CAST(min(created_at) AS timestamptz) AS oldest,
    (SELECT count(*) FROM attempts b WHERE b.given_back AND b.graded_at > CAST(@back_after AS timestamptz)) AS back
FROM attempts WHERE graded_at IS NULL;

-- name: LateExamSubmits :many
-- The Exam Submits that wait since before @before, or with note.
SELECT p.email, a.course, a.unit FROM attempts a JOIN people p ON p.id = a.person_id
WHERE a.graded_at IS NULL AND a.assignment_id IS NOT NULL AND (a.note = @note OR a.created_at < @before)
ORDER BY a.id LIMIT 10;

-- name: ListUngraded :many
-- Ungraded Attempts whose grade job was given up.
SELECT id FROM attempts WHERE graded_at IS NULL AND NOT EXISTS (SELECT 1 FROM jobs WHERE kind = 'grade' AND target = attempts.id)
ORDER BY id LIMIT $1;

-- name: LastStored :one
SELECT CAST((SELECT stored_at FROM cmi5_statements ORDER BY stored_at DESC LIMIT 1) AS timestamptz) AS at;

-- name: ListProjects :many
-- Every project, or one when project_id is not 0, with its newest revision and its newest and live releases, for the list.
SELECT p.*, CAST(coalesce(r.number, 0) AS integer) AS revision, CAST(coalesce(r.email, '') AS text) AS saved_by, r.created_at AS saved_at, CAST(coalesce(r.by_key, false) AS boolean) AS saved_by_key,
    CAST(EXISTS (SELECT 1 FROM revision_files rf WHERE rf.revision_id = r.id AND rf.path = ('courses/' || p.slug || '/banner.png')) AS boolean) AS banner,
    CAST(coalesce(l.id, 0) AS bigint) AS release_id, CAST(CASE WHEN l.state = 'published' AND EXISTS (SELECT 1 FROM courses c WHERE c.id = l.course_id AND c.status = 'retired'
        UNION ALL SELECT 1 FROM blueprints b WHERE b.id = l.blueprint_id AND b.status = 'retired') THEN 'retired' ELSE coalesce(l.state, '') END AS text) AS state, CAST(coalesce(l.number, 0) AS integer) AS number,
    CAST(coalesce(l.revision, 0) AS integer) AS release_revision, CAST(coalesce(l.email, '') AS text) AS submitter,
    CAST(coalesce((SELECT u.email FROM release_reviewers rr JOIN people u ON u.id = rr.person_id
        WHERE rr.release_id = l.id AND (u.is_admin OR u.is_author) AND NOT u.disabled AND NOT u.deleting), '') AS text) AS reviewer,
    CAST(coalesce((SELECT max(x.number) FROM releases x LEFT JOIN courses c ON c.id = x.course_id LEFT JOIN blueprints b ON b.id = x.blueprint_id
        WHERE x.project_id = p.id AND (c.status = 'approved' OR b.status = 'approved')), 0) AS integer) AS live,
    CAST(coalesce(l.state, '') = 'testing' AND EXISTS (SELECT 1 FROM test_runs t JOIN ranges g ON g.id = t.range_id AND g.state NOT IN ('failed', 'destroying')
        WHERE t.release_id = l.id AND t.state NOT IN ('passed', 'failed')) AS boolean) AS testing,
    CAST((SELECT count(*) FROM unit_reports u WHERE p.kind = 'course' AND u.course = p.slug AND u.closed_at IS NULL) AS integer) AS reports,
    CAST(coalesce((SELECT c.title FROM courses c WHERE c.id = l.course_id), (SELECT b.name FROM blueprints b WHERE b.id = l.blueprint_id), nullif(r.title, ''), p.slug) AS text) AS title
FROM projects p
LEFT JOIN revisions r ON r.project_id = p.id AND r.number = (SELECT max(x.number) FROM revisions x WHERE x.project_id = p.id)
LEFT JOIN releases l ON l.project_id = p.id AND l.id = (SELECT max(x.id) FROM releases x WHERE x.project_id = p.id)
WHERE CAST(@project_id AS bigint) = 0 OR p.id = @project_id
ORDER BY p.kind, p.slug;

-- name: ScenariosOn :many
-- The Scenarios that stop being available once another release of a project takes the place of the one that is live. One
-- that was revised since is named only while something still rests on it.
SELECT s.id, s.name, CAST(w.n AS integer) AS waiting, CAST(w.trains AS boolean) AS trains
FROM (SELECT x.*,
    (SELECT count(*) FROM simulations m WHERE m.scenario_id = x.id AND m.state <> 'ended') AS n,
    EXISTS (SELECT 1 FROM work_role_scenarios p JOIN work_roles r ON r.id = p.work_role_id WHERE p.scenario_id = x.id AND r.archived_at IS NULL) AS trains
    FROM scenarios x) w JOIN scenarios s ON s.id = w.id
WHERE (EXISTS (SELECT 1 FROM blueprints b WHERE CAST(@kind AS text) = 'design' AND b.slug = @slug AND b.status = 'approved' AND b.id = s.blueprint_id AND s.course_id = 0)
    OR EXISTS (SELECT 1 FROM courses c WHERE CAST(@kind AS text) = 'course' AND c.slug = @slug AND c.status = 'approved' AND c.id = s.course_id))
    AND (w.n > 0 OR w.trains OR NOT EXISTS (SELECT 1 FROM scenarios y WHERE y.previous = s.id))
ORDER BY s.name, s.id;

-- name: DesignCards :many
-- What the list of Range designs says of each: the release people get, else its newest, and what uses the design.
SELECT l.project_id, b.id, b.tags, CAST(b.banner IS NOT NULL AS boolean) AS banner, b.range_config,
    CAST((SELECT count(DISTINCT c.slug) FROM course_designs d JOIN courses c ON c.id = d.course_id WHERE d.slug = b.slug AND c.status = 'approved') AS integer) AS courses,
    CAST((SELECT count(*) FROM scenarios sc JOIN blueprints x ON x.id = sc.blueprint_id WHERE x.slug = b.slug AND sc.course_id = 0) AS integer) AS scenarios
FROM releases l JOIN blueprints b ON b.id = l.blueprint_id
WHERE l.id = coalesce((SELECT max(x.id) FROM releases x JOIN blueprints y ON y.id = x.blueprint_id WHERE x.project_id = l.project_id AND y.status = 'approved'),
    (SELECT max(x.id) FROM releases x WHERE x.project_id = l.project_id));

-- name: DraftConfigs :many
-- The range configs of the designs nobody made a release of yet, as they were saved last.
SELECT p.id AS project_id, d.data FROM projects p
JOIN revisions r ON r.project_id = p.id AND r.number = (SELECT max(x.number) FROM revisions x WHERE x.project_id = p.id)
JOIN revision_files f ON f.revision_id = r.id AND f.path = 'blueprints/' || p.slug || '/range-config.yml'
JOIN project_files d ON d.project_id = p.id AND d.sha256 = f.sha256
WHERE p.kind = 'design' AND NOT EXISTS (SELECT 1 FROM releases l WHERE l.project_id = p.id);

-- name: GetProject :one
SELECT * FROM projects WHERE id = $1;

-- name: ProjectNamed :one
SELECT * FROM projects WHERE kind = $1 AND slug = $2;

-- name: AddProject :one
INSERT INTO projects (kind, slug) VALUES ($1, $2) RETURNING *;

-- name: DeleteProject :exec
DELETE FROM projects WHERE id = $1;

-- name: LinkProject :exec
UPDATE projects SET source_id = $2 WHERE id = $1;

-- name: UnlinkProjects :exec
UPDATE projects SET source_id = NULL WHERE source_id = $1;

-- name: SaveProjectFile :execrows
INSERT INTO project_files (project_id, sha256, size, data) VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING;

-- name: GrowProject :exec
UPDATE projects SET bytes = bytes + @more WHERE id = @id;

-- name: CountProject :one
-- Counts anew what a project takes, as save in internal/catalog/forge.go adds it up.
UPDATE projects SET bytes = coalesce((SELECT sum(f.size) FROM project_files f WHERE f.project_id = projects.id), 0)
    + coalesce((SELECT sum(200 + octet_length(r.note) + octet_length(r.left_out)) FROM revisions r WHERE r.project_id = projects.id), 0)
    + coalesce((SELECT sum(200 + 2 * octet_length(f.path)) FROM revision_files f JOIN revisions r ON r.id = f.revision_id WHERE r.project_id = projects.id), 0)
WHERE projects.id = $1 RETURNING bytes;

-- name: ForgeUse :one
-- What the Forge keeps, in bytes: a row for each project, release and archive, and none of what is in them.
SELECT CAST(coalesce((SELECT sum(bytes) FROM projects), 0) + coalesce((SELECT sum(bytes) FROM releases), 0)
    + coalesce((SELECT sum(length(archive)) FROM dependency_archives), 0) AS bigint) AS used;

-- name: LargestProject :one
SELECT kind, slug, bytes FROM projects ORDER BY bytes DESC, id LIMIT 1;

-- name: RevisionMakers :many
-- Who saved each revision of a project, and who had linked the repository it came from, oldest first.
SELECT number, person, email, linked_by, linked_email, commit_emails FROM revisions WHERE project_id = $1 ORDER BY number;

-- name: Holders :many
-- The first and the last revision of each maker of a project that hold a file's content, wherever in the tree, as Contributors looks for it.
SELECT r.person, r.email, r.linked_by, r.linked_email, f.sha256, CAST(min(r.number) AS integer) AS first, CAST(max(r.number) AS integer) AS last
FROM revision_files f JOIN revisions r ON r.id = f.revision_id WHERE r.project_id = $1 GROUP BY r.person, r.email, r.linked_by, r.linked_email, f.sha256;

-- name: DropRevisions :exec
-- The revisions of a project with the numbers given (an In list).
DELETE FROM revisions WHERE project_id = @project_id AND strpos(@numbers, '//' || CAST(number AS text) || '//') > 0;

-- name: DropLooseFiles :exec
-- The files of a project that no revision of it holds.
DELETE FROM project_files WHERE project_files.project_id = @project_id AND project_files.sha256 IN (
    SELECT p.sha256 FROM project_files p WHERE p.project_id = @project_id
    EXCEPT SELECT f.sha256 FROM revision_files f JOIN revisions r ON r.id = f.revision_id WHERE r.project_id = @project_id);

-- name: RevisionContent :many
-- Every file of a revision.
SELECT f.path, p.data FROM revision_files f JOIN revisions r ON r.id = f.revision_id
JOIN project_files p ON p.project_id = r.project_id AND p.sha256 = f.sha256 WHERE f.revision_id = $1 ORDER BY f.path;

-- name: RevisionTree :many
SELECT f.path, f.sha256, p.size FROM revision_files f JOIN revisions r ON r.id = f.revision_id
JOIN project_files p ON p.project_id = r.project_id AND p.sha256 = f.sha256 WHERE f.revision_id = $1 ORDER BY f.path;

-- name: ProjectFile :one
SELECT data FROM project_files WHERE project_id = $1 AND sha256 = $2;

-- name: FileVersions :many
-- The digest of the file at path in each revision of a project that has it.
SELECT r.number, f.sha256 FROM revision_files f JOIN revisions r ON r.id = f.revision_id WHERE r.project_id = $1 AND f.path = $2;

-- name: ProjectFilesIn :many
-- The files of a project with the digests given (an In list).
SELECT sha256, data FROM project_files WHERE project_id = @project_id AND strpos(@digests, '//' || sha256 || '//') > 0;

-- name: AddRevisionFile :exec
INSERT INTO revision_files (revision_id, path, sha256) VALUES ($1, $2, $3);

-- name: AddRevision :one
INSERT INTO revisions (project_id, number, person, email, note, commit_id, commit_emails, left_out, title, by_key, linked_by, linked_email) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12) RETURNING *;

-- name: LastRevision :one
SELECT * FROM revisions WHERE project_id = $1 ORDER BY number DESC LIMIT 1;

-- name: FirstRevision :one
SELECT * FROM revisions WHERE project_id = $1 ORDER BY number LIMIT 1;

-- name: GetRevision :one
SELECT * FROM revisions WHERE project_id = $1 AND number = $2;

-- name: LiveDesigns :many
SELECT id FROM blueprints WHERE status = 'approved' ORDER BY id;

-- name: ListRevisions :many
-- A page of a project's revisions, newest first, older than number below (0: from the newest).
SELECT r.id, r.number, r.email, r.by_key, r.note, r.commit_id, r.created_at,
    CAST(coalesce((SELECT max(b.number) FROM revisions b WHERE b.project_id = r.project_id AND b.number < r.number), 0) AS integer) AS before
FROM revisions r
WHERE r.project_id = @project_id AND (@below = 0 OR r.number < @below) ORDER BY r.number DESC LIMIT 50;

-- name: Contributors :many
-- Who made what a release of revision number holds: who saved any revision since the last release that went live
-- (published, 0 for none), and who saved, whenever it was, a file it holds that the live one does not. Of a revision pulled
-- from a repository, so is whoever had linked that, also once it is unlinked; and who holds the link now.
WITH made AS (
    SELECT r.person, r.email, r.linked_by, r.linked_email FROM revisions r JOIN revisions n ON n.project_id = r.project_id AND n.number = @number
    WHERE r.project_id = @project_id AND r.number <= @number AND (r.number > @published OR EXISTS (
        SELECT 1 FROM revision_files f JOIN revision_files h ON h.revision_id = n.id AND h.sha256 = f.sha256
        WHERE f.revision_id = r.id AND NOT EXISTS (
            SELECT 1 FROM revisions l JOIN revision_files o ON o.revision_id = l.id
            WHERE l.project_id = @project_id AND l.number = @published AND o.sha256 = f.sha256))))
SELECT person, email FROM made
UNION SELECT linked_by, linked_email FROM made WHERE linked_by <> 0
UNION SELECT s.linked_by, s.created_by FROM sources s JOIN projects p ON p.source_id = s.id WHERE p.id = @project_id;

-- name: CommitEmails :many
-- Who the commits pulled since the last release that went live say they are by, a commit's emails in a row.
SELECT DISTINCT commit_emails FROM revisions WHERE project_id = @project_id AND number <= @number AND number > @published AND commit_emails <> '';

-- name: AddRelease :one
INSERT INTO releases (project_id, revision, course_id, blueprint_id, number, digest, person, email, bytes)
VALUES (@project_id, @revision, sqlc.narg(course_id), sqlc.narg(blueprint_id), @number, @digest, @person, @email, @bytes) RETURNING *;

-- name: GetRelease :one
SELECT * FROM releases WHERE id = $1;

-- name: ListReleases :many
SELECT sqlc.embed(r), CAST(coalesce(c.status, b.status, '') AS text) AS status FROM releases r LEFT JOIN courses c ON c.id = r.course_id
LEFT JOIN blueprints b ON b.id = r.blueprint_id WHERE r.project_id = $1 ORDER BY r.id DESC;

-- name: OpenRelease :one
SELECT * FROM releases WHERE project_id = $1 AND state IN ('testing', 'review', 'approved');

-- name: LastPublished :one
-- The project's newest release that went live.
SELECT * FROM releases WHERE project_id = $1 AND published_at IS NOT NULL ORDER BY id DESC LIMIT 1;

-- name: ReleaseState :execrows
-- Only from the state the caller read.
UPDATE releases SET state = @state, reason = @reason, problem = '' WHERE id = @id AND state = @was;

-- name: SubmitRelease :execrows
-- Whoever sends it to review speaks for it, so they count as one who made it.
UPDATE releases SET state = 'review', note = $2, person = $3, email = $4 WHERE id = $1 AND state = 'testing';

-- name: LetCode :exec
UPDATE releases SET code_by = $2, code_at = $3, code_affects = $4 WHERE id = $1;

-- name: ApproveRelease :execrows
UPDATE releases SET state = 'approved', approver = $2, approver_email = $3, rank = $4, reason = $5, problem = '' WHERE id = $1 AND state = 'review';

-- name: ReleaseProblem :exec
UPDATE releases SET problem = @problem, tries = @tries, try_at = @try_at WHERE id = @id AND state = 'approved';

-- name: PublishRelease :execrows
UPDATE releases SET state = 'published', problem = '', published_at = now() WHERE id = $1 AND state = 'approved';

-- name: WaitingReleases :many
-- The approved releases that are not live and due for another try.
SELECT id FROM releases WHERE state = 'approved' AND (try_at IS NULL OR try_at <= @now) ORDER BY id;

-- name: DropCourse :exec
UPDATE courses SET status = 'replaced' WHERE id = $1 AND status = 'candidate';

-- name: DropBlueprint :exec
UPDATE blueprints SET status = 'replaced' WHERE id = $1 AND status = 'candidate';

-- name: RequestReviewer :exec
INSERT INTO release_reviewers (release_id, person_id) VALUES ($1, $2);

-- name: RequestedReviewer :one
SELECT u.email FROM release_reviewers rr JOIN people u ON u.id = rr.person_id
WHERE rr.release_id = $1 AND (u.is_admin OR u.is_author) AND NOT u.disabled AND NOT u.deleting;

-- name: ListApprovers :many
SELECT id, email, is_admin FROM people WHERE (is_admin OR is_author) AND NOT disabled AND NOT deleting ORDER BY id;

-- name: ReleaseOfVersion :one
-- The published release that Course or design version id is, and whether it is the newest one of its project that was.
SELECT sqlc.embed(r), CAST(NOT EXISTS (SELECT 1 FROM releases x WHERE x.project_id = r.project_id AND x.published_at IS NOT NULL AND x.id > r.id) AS boolean) AS newest
FROM releases r WHERE r.published_at IS NOT NULL AND CASE WHEN CAST(@course AS boolean) THEN r.course_id ELSE r.blueprint_id END = CAST(@id AS bigint);

-- name: BringBackCourse :execrows
UPDATE courses SET status = 'approved' WHERE id = $1 AND status = 'retired';

-- name: BringBackBlueprint :execrows
UPDATE blueprints SET status = 'approved' WHERE id = $1 AND status = 'retired';

-- name: OpenArchivedBoards :exec
-- The boards that a Retire froze go on with the release that is back; those of Assignments that moved on stay as they were.
DELETE FROM board_archives WHERE board_archives.course_id = $1 AND assignment_id IN (SELECT a.id FROM assignments a WHERE a.course_id = $1);

-- name: ReplaceLiveCourse :exec
-- The live release makes room for a newer one. An Assignment that names it still gives it, unlike one that was retired.
UPDATE courses SET status = 'replaced' WHERE slug = $1 AND status = 'approved';

-- name: ProjectUses :many
-- What still uses the releases of project id, a line for each.
SELECT CAST('the Assignment of ' || c.title AS text) AS use FROM assignments a JOIN releases l ON l.course_id = a.course_id JOIN courses c ON c.id = a.course_id WHERE l.project_id = @id
UNION SELECT CAST('the Campaign ' || a.title AS text) FROM campaign_courses cc JOIN releases l ON l.course_id = cc.course_id JOIN assignments a ON a.id = cc.assignment_id WHERE l.project_id = @id
UNION SELECT CAST('the work of ' || p.email AS text) FROM course_people s JOIN releases l ON l.course_id = s.course_id JOIN people p ON p.id = s.person_id WHERE l.project_id = @id
UNION SELECT CAST('the work of ' || p.email AS text) FROM attempts s JOIN releases l ON l.course_id = s.course_id JOIN people p ON p.id = s.person_id WHERE l.project_id = @id
UNION SELECT CAST('the work of ' || p.email AS text) FROM registrations s JOIN releases l ON l.course_id = s.course_id JOIN people p ON p.id = s.person_id WHERE l.project_id = @id
UNION SELECT CAST('release ' || c.version || ' of ' || c.title AS text) FROM course_designs d JOIN releases l ON l.blueprint_id = d.blueprint_id JOIN courses c ON c.id = d.course_id WHERE l.project_id = @id
UNION SELECT CAST('a Range of ' || p.email AS text) FROM ranges r JOIN releases l ON l.blueprint_id = r.blueprint_id JOIN people p ON p.id = r.person_id WHERE l.project_id = @id
UNION SELECT CAST('an Assignment of the design' AS text) FROM assignments a JOIN projects p ON p.slug = a.slug WHERE a.kind = 'blueprint' AND p.kind = 'design' AND p.id = @id
UNION SELECT CAST('the work of ' || x.email AS text) FROM course_launches s JOIN projects p ON p.slug = s.course JOIN people x ON x.id = s.person_id WHERE p.kind = 'course' AND p.id = @id
UNION SELECT CAST('the work of ' || x.email AS text) FROM unit_passes s JOIN projects p ON p.slug = s.course JOIN people x ON x.id = s.person_id WHERE p.kind = 'course' AND p.id = @id
UNION SELECT CAST('the record reader ' || s.name AS text) FROM lrs_readers s JOIN projects p ON p.slug = s.slug WHERE p.kind = 'course' AND p.id = @id
ORDER BY use;

-- name: ProjectLive :one
-- The number of the project's live release, 0 for none.
SELECT CAST(coalesce(max(l.number), 0) AS integer) AS live FROM releases l LEFT JOIN courses c ON c.id = l.course_id LEFT JOIN blueprints b ON b.id = l.blueprint_id
WHERE l.project_id = $1 AND (c.status = 'approved' OR b.status = 'approved');

-- name: ForgetCourseSettings :exec
-- What is kept by a project's name goes with it, so a later one of that name starts new.
DELETE FROM course_settings WHERE slug IN (SELECT slug FROM projects WHERE id = $1 AND kind = 'course');

-- name: ForgetBlueprintSettings :exec
DELETE FROM blueprint_settings WHERE slug IN (SELECT slug FROM projects WHERE id = $1 AND kind = 'design');

-- name: ForgetBlueprintLaunches :exec
DELETE FROM blueprint_launches WHERE slug IN (SELECT slug FROM projects WHERE id = $1 AND kind = 'design');

-- name: DeleteProjectCourses :exec
DELETE FROM courses WHERE id IN (SELECT course_id FROM releases WHERE project_id = $1);

-- name: DeleteProjectBlueprints :exec
DELETE FROM blueprints WHERE id IN (SELECT blueprint_id FROM releases WHERE project_id = $1);

-- name: ListSources :many
SELECT * FROM sources ORDER BY url, ref;

-- name: GetSource :one
SELECT * FROM sources WHERE id = $1;

-- name: AddSource :one
INSERT INTO sources (url, ref, private, username, credential, host_key, linked_by, created_by) VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING *;

-- name: DeleteSource :exec
DELETE FROM sources WHERE id = $1;

-- name: SourcePulled :exec
UPDATE sources SET commit_id = $2, commit_author = $3, commit_message = $4, pulled_at = now(), problem = '' WHERE id = $1;

-- name: SourceProblem :exec
UPDATE sources SET problem = $2 WHERE id = $1;

-- name: AddTestRun :one
INSERT INTO test_runs (release_id, unit, range_id, person, email, workstation) VALUES ($1, $2, 0, $3, $4, $5) RETURNING *;

-- name: TestRunRange :exec
UPDATE test_runs SET range_id = $2 WHERE id = $1;

-- name: GetTestRun :one
SELECT * FROM test_runs WHERE id = $1;

-- name: ListTestRuns :many
-- The test runs of a release, the newest of each Range Unit, or of the Range design (''), first. gone: its Range did not
-- deploy or is no longer there.
SELECT sqlc.embed(t), CAST(NOT EXISTS (SELECT 1 FROM ranges r WHERE r.id = t.range_id AND r.state NOT IN ('failed', 'destroying')) AS boolean) AS gone, g.look_until,
    CAST(coalesce(g.number, 0) AS integer) AS range_number
FROM test_runs t LEFT JOIN ranges g ON g.id = t.range_id AND g.state <> 'destroying' WHERE t.release_id = $1 ORDER BY t.unit, t.id DESC;

-- name: DesignTests :many
-- The test run of each Range design release that an approval counts: the newest that finished, else the newest.
SELECT CAST(r.blueprint_id AS bigint) AS blueprint, sqlc.embed(t) FROM test_runs t JOIN releases r ON r.id = t.release_id
WHERE r.blueprint_id IS NOT NULL AND t.id = coalesce((SELECT max(x.id) FROM test_runs x WHERE x.release_id = r.id AND x.state IN ('passed', 'failed')),
    (SELECT max(x.id) FROM test_runs x WHERE x.release_id = r.id));

-- name: MoveTestRun :execrows
UPDATE test_runs SET state = @state, answers = @answers, untouched = @untouched, solved = @solved WHERE id = @id AND state = @was;

-- name: AddKey :one
INSERT INTO api_keys (person_id, name, hash, expires_at, opens) VALUES ($1, $2, $3, $4, $5) RETURNING *;

-- name: ListKeys :many
SELECT * FROM api_keys WHERE person_id = $1 ORDER BY id;

-- name: DeleteKey :execrows
DELETE FROM api_keys WHERE id = $1 AND person_id = $2;

-- name: DeletePersonKeys :exec
DELETE FROM api_keys WHERE person_id = $1;

-- name: PersonOfKey :one
-- Who holds this key, while it and they are good. Someone who has no password but signs in with single sign-on has done so
-- since @sso_since: the identity provider tells Guildhall of nobody who left. owns and belongs are those of GetSessionPerson.
SELECT p.id, k.id AS key_id, k.used_at, k.opens,
    CAST((p.is_admin AND EXISTS (SELECT 1 FROM organizations o WHERE o.retired_at IS NULL))
        OR EXISTS (SELECT 1 FROM organization_people m JOIN organizations o ON o.id = m.organization_id WHERE m.person_id = p.id AND m.owner AND o.retired_at IS NULL) AS boolean) AS owns,
    CAST(EXISTS (SELECT 1 FROM organization_people m JOIN organizations o ON o.id = m.organization_id WHERE m.person_id = p.id AND o.retired_at IS NULL) AS boolean) AS belongs
FROM api_keys k JOIN people p ON p.id = k.person_id
WHERE k.hash = $1 AND k.expires_at > @now AND NOT p.disabled AND NOT p.deleting
    AND (p.password_hash <> '' OR p.oidc_subject IS NULL OR p.sso_at > @sso_since);

-- name: KeyUsed :exec
UPDATE api_keys SET used_at = $2 WHERE id = $1;

-- name: DeleteEveryKey :exec
DELETE FROM api_keys;

-- name: ListLMS :many
SELECT lms.*, (SELECT count(*) FROM people p WHERE p.lms_id = lms.id) AS people,
    (SELECT count(*) FROM ranges r JOIN people p ON p.id = r.person_id WHERE p.lms_id = lms.id) AS ranges
FROM lms ORDER BY name;

-- name: GetLMS :one
SELECT * FROM lms WHERE id = $1;

-- name: AddLMS :one
INSERT INTO lms (name, fetch_url, endpoint, private, enabled, max_people, max_ranges) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id;

-- name: SetLMS :execrows
UPDATE lms SET name = $2, fetch_url = $3, endpoint = $4, private = $5, enabled = $6, max_people = $7, max_ranges = $8 WHERE id = $1;

-- name: DeleteLMS :execrows
DELETE FROM lms WHERE lms.id = $1 AND NOT EXISTS (SELECT 1 FROM people p WHERE p.lms_id = $1);

-- name: LMSPerson :one
SELECT * FROM people WHERE lms_id = @lms_id AND lms_home = @home AND lms_name = @name;

-- name: AddLMSPerson :one
INSERT INTO people (email, password_hash, lms_id, lms_home, lms_name) VALUES (@email, '', @lms_id, @home, @name) RETURNING *;

-- name: LMSUse :one
-- How many accounts an LMS has here, and how many Ranges they hold.
SELECT (SELECT count(*) FROM people p WHERE p.lms_id = @id) AS people,
    (SELECT count(*) FROM ranges r JOIN people p ON p.id = r.person_id WHERE p.lms_id = @id) AS ranges;

-- name: LMSCourses :many
-- The Courses an account of another LMS was launched into, while that LMS may.
SELECT cp.slug FROM course_people cp JOIN people p ON p.id = cp.person_id JOIN lms ON lms.id = p.lms_id WHERE p.id = $1 AND lms.enabled;

-- name: AddLogin :exec
INSERT INTO sessions (token_hash, person_id, expires_at) VALUES ($1, $2, $3);

-- name: CourseByKey :one
SELECT c.* FROM courses c JOIN course_packages p ON p.course_id = c.id WHERE p.activity_key = $1;

-- name: AddLMSSession :one
INSERT INTO lms_sessions (lms_id, person_id, course_id, slug, unit, au, login, fetch_hash, endpoint, token, actor, registration, activity, template,
    mode, mastery, return_url, started_at, seen_at)
VALUES (@lms_id, @person_id, @course_id, @slug, @unit, @au, @login, @fetch_hash, @endpoint, @token, @actor, @registration, @activity, @template,
    @mode, @mastery, @return_url, @now, @now) RETURNING *;

-- name: GetLMSSession :one
SELECT * FROM lms_sessions WHERE id = $1;

-- name: LMSSessionOf :one
-- The launch a login came from.
SELECT s.* FROM lms_sessions s JOIN sessions l ON l.token_hash = s.login WHERE s.login = @login;

-- name: LMSSessionByFetch :one
SELECT * FROM lms_sessions WHERE fetch_hash = $1;

-- name: PersonLMSSessions :many
-- A person's launches of a Range Unit, the last first.
SELECT * FROM lms_sessions WHERE person_id = $1 AND slug = $2 AND unit = $3 ORDER BY id DESC;

-- name: SeenLMSSession :exec
UPDATE lms_sessions SET seen_at = $2 WHERE id = $1;

-- name: EndingLMSSession :exec
UPDATE lms_sessions SET ending = true WHERE id = $1;

-- name: EndLMSSession :exec
UPDATE lms_sessions SET ended_at = @at WHERE id = @id;

-- name: GradeLMSSession :exec
UPDATE lms_sessions SET graded = true, passed = $2, points = $3, total = $4 WHERE id = $1;

-- name: TellLMSSession :exec
UPDATE lms_sessions SET passed = $2, points = $3, total = $4 WHERE id = $1;

-- name: PutLMSResult :exec
INSERT INTO lms_results (person_id, registration, slug, unit, passed, points, total) VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: TakeLMSResult :one
DELETE FROM lms_results WHERE person_id = @person_id AND registration = @registration AND slug = @slug AND unit = @unit AND (passed OR CAST(@failed AS boolean))
RETURNING *;

-- name: LMSTold :one
-- Whether a launch of the registration says verb of the unit, sent or about to be.
SELECT EXISTS (SELECT 1 FROM lms_statements t JOIN lms_sessions s ON s.id = t.session_id
    WHERE s.person_id = @person_id AND s.registration = @registration AND s.slug = @slug AND s.unit = @unit AND t.verb = @verb);

-- name: ClearLMSToken :exec
-- The token goes once the launch has ended and all is sent.
UPDATE lms_sessions SET token = @empty WHERE lms_sessions.id = @id AND ended_at IS NOT NULL
    AND NOT EXISTS (SELECT 1 FROM lms_statements t WHERE t.session_id = lms_sessions.id AND t.sent_at IS NULL);

-- name: LMSProblem :exec
UPDATE lms_sessions SET problem = $2, stopped = $3 WHERE id = $1 AND NOT stopped;

-- name: ResumeLMSSession :exec
UPDATE lms_sessions SET stopped = false WHERE id = $1;

-- name: UngradedSubmit :one
SELECT EXISTS (SELECT 1 FROM attempts WHERE simulation_id=0 AND person_id = $1 AND course = $2 AND unit = $3 AND graded_at IS NULL);

-- name: LMSSessionsToEnd :many
-- Those asked to end, unseen since @idle, or since @login when they have a Range, or whose Range is gone after a graded
-- Submit; none with a Submit still ungraded.
SELECT s.* FROM lms_sessions s WHERE s.ended_at IS NULL
    AND (s.ending
        OR s.seen_at < @login
        OR (s.seen_at < @idle AND NOT EXISTS (SELECT 1 FROM ranges r WHERE NOT EXISTS (SELECT 1 FROM simulation_seats z WHERE z.range_id=r.id) AND r.person_id = s.person_id AND r.course = s.slug AND r.unit = s.unit AND r.state <> 'failed'))
        OR (s.graded AND NOT EXISTS (SELECT 1 FROM ranges r WHERE NOT EXISTS (SELECT 1 FROM simulation_seats z WHERE z.range_id=r.id) AND r.person_id = s.person_id AND r.course = s.slug AND r.unit = s.unit)))
    AND NOT EXISTS (SELECT 1 FROM attempts a WHERE a.simulation_id=0 AND a.person_id = s.person_id AND a.course = s.slug AND a.unit = s.unit AND a.graded_at IS NULL);

-- name: AddLMSStatement :exec
INSERT INTO lms_statements (id, session_id, seq, verb, body, at) VALUES ($1, $2, $3, $4, $5, $6);

-- name: LMSStatements :many
SELECT * FROM lms_statements WHERE session_id = $1 ORDER BY seq;

-- name: NextLMSStatement :one
SELECT t.* FROM lms_statements t JOIN lms_sessions s ON s.id = t.session_id WHERE s.id = $1 AND NOT s.stopped AND t.sent_at IS NULL ORDER BY t.seq LIMIT 1;

-- name: DropLMSStatements :exec
-- What a launch has not sent, but for one.
DELETE FROM lms_statements WHERE session_id = @session_id AND sent_at IS NULL AND id <> @but;

-- name: CarryLMSStatement :exec
-- A later launch sends the statement before its own.
UPDATE lms_statements SET session_id = @session_id, seq = 0 WHERE id = @id;

-- name: LMSStatementSent :exec
UPDATE lms_statements SET sent_at = @at WHERE id = @id;

-- name: LMSStatementUnsure :exec
UPDATE lms_statements SET unsure = $2 WHERE id = $1;

-- name: UnsentLMSSessions :many
-- The launches of an LMS with something left to send.
SELECT DISTINCT s.id FROM lms_sessions s JOIN lms_statements t ON t.session_id = s.id WHERE s.lms_id = $1 AND NOT s.stopped AND t.sent_at IS NULL;

-- name: ListLMSSessions :many
SELECT s.id, s.person_id, s.unit, s.mode, s.started_at, s.ended_at, s.ending, s.graded, s.passed, s.points, s.total, s.problem, s.stopped,
    lms.name AS lms, lms.enabled, p.lms_name, c.title, c.version,
    (SELECT count(*) FROM lms_statements t WHERE t.session_id = s.id AND t.sent_at IS NULL) AS unsent
FROM lms_sessions s JOIN lms ON lms.id = s.lms_id JOIN people p ON p.id = s.person_id JOIN courses c ON c.id = s.course_id
WHERE s.lms_id = @lms_id AND s.id < @before ORDER BY s.id DESC LIMIT 50;

-- name: SetStarted :exec
-- The person goes on with release id, which the package they were launched from names.
INSERT INTO course_people (person_id, slug, course_id) VALUES ($1, $2, $3)
ON CONFLICT (person_id, slug) DO UPDATE SET course_id = EXCLUDED.course_id;

-- name: RemovalPortfolios :many
-- Former members retain work too. Never fetch submission text for a removal review.
SELECT person_id, revision, submission <> '' AS submitted, mark, previous_mark,
       shared_feedback <> '' AS shared
FROM campaign_portfolios WHERE assignment_id = $1 ORDER BY person_id;

-- name: LibraryPins :many
-- Only standalone approvals have a Galaxy archive with the reviewed package digest.
SELECT d.kind, d.name, d.version FROM dependencies d JOIN dependency_archives a ON a.dependency_id = d.id
WHERE d.origin = 'galaxy' AND d.status = 'approved' AND d.installed_at IS NOT NULL AND d.lent_over IS NULL
ORDER BY d.kind, d.name;

-- name: BeginCourse :exec
INSERT INTO course_starts (person_id, course_id) VALUES ($1, $2)
ON CONFLICT (person_id, course_id) DO NOTHING;

-- name: GuideNotes :one
SELECT revision, notes FROM instructor_guides WHERE course_id = $1;

-- name: WriteGuide :execrows
INSERT INTO instructor_guides (course_id, revision, notes) VALUES (@course_id, CAST(@base AS bigint) + 1, @notes)
ON CONFLICT (course_id) DO UPDATE SET notes = excluded.notes, revision = excluded.revision
WHERE instructor_guides.revision = CAST(@base AS bigint);

-- name: StudyPaths :many
SELECT * FROM study_paths ORDER BY id;

-- name: AddStudyPath :one
INSERT INTO study_paths (draft) VALUES ($1) RETURNING id;

-- name: UpdateStudyPath :execrows
UPDATE study_paths SET draft = @draft, revision = revision + 1 WHERE id = @id AND revision = @base;

-- name: PublishStudyPath :execrows
UPDATE study_paths SET published = draft, published_at = now(), revision = revision + 1 WHERE id = @id AND revision = @base AND draft = @reviewed;

-- name: VisibleStudyPaths :many
SELECT published FROM study_paths WHERE published_at IS NOT NULL ORDER BY published_at, id;

-- name: HideStudyPath :execrows
UPDATE study_paths SET published = '', published_at = NULL, revision = revision + 1 WHERE id = @id AND revision = @base;

-- name: CreateScenario :one
INSERT INTO scenarios (name,description,blueprint_id,course_id,unit,previous,minutes,rules,resources,guide) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id;

-- name: GetScenario :one
SELECT * FROM scenarios WHERE id = $1;

-- name: ListScenarios :many
SELECT * FROM scenarios ORDER BY id DESC;

-- name: SimulationRunners :many
-- The one answer to who may run a Simulation, besides an Admin: who is named or belongs to what was chosen for it, and may
-- work now. For one Simulation and one person, or with 0 for all. Package catalog's Runs is the only reader that decides.
SELECT x.simulation_id, x.how, p.id, p.email, p.name, p.avatar FROM (
    SELECT n.simulation_id, n.person_id, CAST('named' AS text) AS how FROM simulation_staff n
    UNION ALL SELECT s.id, ci.person_id, 'class' FROM simulations s JOIN class_instructors ci ON ci.class_id = s.class_id WHERE s.run_by = 'class'
    UNION ALL SELECT s.id, i.id, 'instructors' FROM simulations s CROSS JOIN people i WHERE s.run_by = 'instructors'
    UNION ALL SELECT s.id, t.person_id, 'role' FROM simulations s JOIN work_role_trainers t ON t.work_role_id = s.work_role_id
        JOIN work_roles w ON w.id = s.work_role_id JOIN organizations o ON o.id = w.organization_id
        WHERE s.run_by = 'role' AND w.archived_at IS NULL AND o.retired_at IS NULL
) x JOIN people p ON p.id = x.person_id
WHERE (CAST(@simulation AS bigint) = 0 OR x.simulation_id = @simulation) AND (CAST(@person AS bigint) = 0 OR p.id = @person)
    AND (x.how = 'role' OR p.is_instructor OR p.is_admin)
    AND NOT p.disabled AND NOT p.deleting AND p.lms_id IS NULL AND p.invite_hash IS NULL
ORDER BY x.simulation_id, p.email, x.how;

-- name: OpenSimulations :many
SELECT id FROM simulations WHERE state <> 'ended';

-- name: RoleSimulations :many
-- The Simulations for a Work Role of an Organization in use. Nobody trains an archived one any more, so its Owners find them here.
SELECT s.id, s.name, s.state, s.cancelled, s.starts_at, w.id AS work_role_id, w.organization_id, CAST(w.archived_at IS NOT NULL AS boolean) AS archived FROM simulations s
JOIN work_roles w ON w.id = s.work_role_id JOIN organizations o ON o.id = w.organization_id
WHERE s.run_by = 'role' AND o.retired_at IS NULL ORDER BY s.starts_at DESC, s.id DESC;

-- name: GetSimulation :one
SELECT * FROM simulations WHERE id = $1;

-- name: SetSimulationRunners :exec
UPDATE simulations SET run_by = @run_by, class_id = sqlc.narg(class_id), work_role_id = sqlc.narg(work_role_id), instructor_id = sqlc.narg(leads) WHERE id = @id;

-- name: NameSimulationStaff :exec
INSERT INTO simulation_staff (simulation_id, person_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: SimulationPeople :many
-- Who takes part in a Simulation or did.
SELECT person_id FROM simulation_seats WHERE simulation_id = $1;

-- name: ClearSimulationStaff :exec
DELETE FROM simulation_staff WHERE simulation_id = $1;

-- name: SeatRanges :many
-- The Ranges of the seats of the Simulations that have not ended.
SELECT CAST(z.range_id AS bigint) AS range_id, z.simulation_id FROM simulation_seats z JOIN simulations s ON s.id = z.simulation_id
WHERE z.range_id IS NOT NULL AND s.state <> 'ended' AND (CAST(@only_range AS bigint) = 0 OR z.range_id = @only_range);

-- name: ScheduleSimulation :one
INSERT INTO simulations (scenario_id,name,description,starts_at) VALUES ($1,$2,$3,$4) RETURNING id;

-- name: AddSeat :exec
INSERT INTO simulation_seats (simulation_id,person_id) VALUES ($1,$2);

-- name: SeatAccess :execrows
-- Opens, suspends or removes one participant. What they did and their Range stay as they are.
UPDATE simulation_seats SET access = @access WHERE simulation_id = @simulation_id AND person_id = @person_id AND access = @was
AND EXISTS (SELECT 1 FROM simulations s WHERE s.id = @simulation_id AND s.state <> 'ended');

-- name: ChangeSimulation :execrows
UPDATE simulations SET state = @state WHERE id = @id AND state = @previous;

-- name: SeatProblem :exec
UPDATE simulation_seats SET problem = @problem WHERE simulation_id = @simulation_id AND person_id = @person_id AND range_id IS NULL;

-- name: KeepPreviousSeat :exec
INSERT INTO simulation_prior_ranges (simulation_id,person_id,range_id)
SELECT z.simulation_id,z.person_id,z.last_range FROM simulation_seats z
WHERE z.simulation_id = @simulation_id AND z.person_id = @person_id AND z.range_id IS NULL AND z.last_range <> 0;

-- name: BindSeat :execrows
UPDATE simulation_seats SET range_id = CAST(@new_range AS bigint), last_range = CAST(@new_range AS bigint), problem = '', retry_at = NULL, removal_stalled = false
WHERE simulation_id = @simulation_id AND person_id = @person_id AND range_id IS NULL AND access = 'open'
AND EXISTS (SELECT 1 FROM simulations s WHERE s.id = @simulation_id AND s.state IN ('preparing','live'));

-- name: RangeAndLock :one
-- A Range, and whether its Simulation keeps its participant out. One statement: between two, the Range can go, and its
-- seat then no longer says that it was closed.
SELECT sqlc.embed(ranges), CAST(EXISTS (SELECT 1 FROM simulation_seats z JOIN simulations s ON s.id = z.simulation_id WHERE z.range_id = ranges.id AND (s.state <> 'live' OR z.access <> 'open')) AS boolean) AS locked
FROM ranges WHERE ranges.id = $1;

-- name: SimulationSteps :many
SELECT r.id,r.state,r.steps,r.step,r.create_attempted_at FROM ranges r
JOIN simulation_seats z ON z.range_id = r.id JOIN simulations s ON s.id = z.simulation_id
WHERE (CAST(@simulation AS bigint)=0 OR s.id = @simulation)
AND r.state IN ('launching','deploying','snapshotting','failed');

-- name: InspectSeat :one
SELECT r.* FROM ranges r JOIN simulation_seats z ON z.range_id = r.id JOIN simulations s ON s.id = z.simulation_id
WHERE s.id = @simulation AND r.id = @range_id AND r.person_id = z.person_id
AND s.state IN ('preparing','live') AND r.state = 'deployed';

-- name: SharesSeat :one
SELECT CAST(EXISTS (SELECT 1 FROM ranges r JOIN simulation_seats z ON z.range_id = r.id JOIN simulations s ON s.id = z.simulation_id
WHERE r.id = @range_id AND r.person_id = @person_id AND r.person_id = z.person_id AND s.state = 'live' AND z.access = 'open' AND r.state = 'deployed') AS boolean);

-- name: SimulationRoster :many
SELECT s.*, z.person_id, z.range_id, z.last_range, z.problem, z.access, p.email, p.name AS person_name, p.avatar AS person_avatar, r.state_since,
 z.feedback,z.reviewed_at,z.approved_at,help.requested,help.acknowledged,help.resolved,CAST(coalesce(help.task,'') AS text) AS current_task,
 sc.minutes, sc.rules, sc.resources, CAST(coalesce(c.style,'') AS text) AS style,
 CAST(coalesce(m.observation,'') AS text) AS removal,
 z.retry_at, z.removal_stalled,
 CAST(p.disabled OR p.deleting OR p.lms_id IS NOT NULL OR p.invite_hash IS NOT NULL AS boolean) AS unavailable, sc.blueprint_id, sc.course_id, sc.unit,
 CAST(bp.banner IS NOT NULL AS boolean) AS banner,
 CAST(coalesce(r.state, '') AS text) AS range_state, CAST(coalesce(c.slug, '') AS text) AS slug,
 CAST(coalesce(a.points,0) AS integer) AS points, CAST(coalesce(a.total,0) AS integer) AS total
FROM simulations s JOIN scenarios sc ON sc.id = s.scenario_id JOIN blueprints bp ON bp.id = sc.blueprint_id
JOIN simulation_seats z ON z.simulation_id = s.id JOIN people p ON p.id = z.person_id
LEFT JOIN ranges r ON r.id = z.range_id AND r.person_id = z.person_id LEFT JOIN courses c ON c.id = sc.course_id
LEFT JOIN simulation_removals m ON m.range_id=z.last_range AND m.person_id=z.person_id AND m.simulation_id=z.simulation_id
LEFT JOIN simulation_help help ON help.simulation_id=s.id AND help.person_id=z.person_id
LEFT JOIN attempts a ON a.id = (SELECT x.id FROM attempts x WHERE (x.range_id = z.last_range OR x.range_id IN
    (SELECT h.range_id FROM simulation_prior_ranges h WHERE h.simulation_id = z.simulation_id AND h.person_id = z.person_id))
 AND x.person_id = z.person_id AND x.graded_at IS NOT NULL AND NOT x.given_back AND NOT x.incomplete
 ORDER BY x.passed DESC,x.points DESC,x.id LIMIT 1)
WHERE (CAST(@simulation AS bigint) = 0 OR s.id = @simulation)
AND z.person_id BETWEEN CAST(@from_person AS bigint) AND CAST(@to_person AS bigint)
AND (@from_person <> @to_person OR s.state <> 'ended' OR s.cancelled OR @simulation <> 0)
-- Whoever was removed reads their own result again after End, if there is one.
AND (@from_person <> @to_person OR z.access <> 'removed' OR s.state = 'ended' AND NOT s.cancelled AND (z.last_range <> 0 OR a.id IS NOT NULL))
ORDER BY s.starts_at DESC,s.id DESC,p.email;

-- name: ObserveSeatRemoval :exec
INSERT INTO simulation_removals (simulation_id, person_id, range_id, observation)
SELECT z.simulation_id, z.person_id, z.range_id, CAST(@observation AS text)
FROM simulation_seats z WHERE z.range_id = CAST(@equipment AS bigint);

-- name: SimulationEquipment :many
SELECT r.id, r.person_id, r.state, r.number, r.ludus_range_id
FROM simulation_seats z JOIN ranges r ON r.id = z.range_id AND r.person_id = z.person_id
WHERE z.simulation_id = @simulation_id AND r.id = z.last_range;

-- name: RemovableSeat :one
SELECT r.* FROM simulation_seats z JOIN simulations s ON s.id = z.simulation_id
JOIN ranges r ON r.id = z.range_id AND r.person_id = z.person_id
WHERE s.id = @simulation AND r.id = @equipment AND z.last_range = r.id
AND (CASE CAST(@how AS text) WHEN 'retry' THEN s.state = 'ended' OR r.state = 'destroying'
    WHEN 'clear' THEN s.state IN ('preparing','live') AND r.state = 'failed'
    WHEN 'destroy' THEN s.state IN ('preparing','live') AND r.state <> 'destroying' ELSE false END)
AND NOT EXISTS (SELECT 1 FROM jobs j WHERE j.kind = 'destroy' AND j.target = r.id);

-- name: SeatRetry :exec
UPDATE simulation_seats SET retry_at = @retry_at, removal_stalled = @removal_stalled
WHERE range_id = CAST(@equipment AS bigint);

-- name: SimulationDirectory :many
-- No instructions, identities, attempts or deployment logs on the directory and Home.
SELECT s.id,s.name,s.starts_at,s.state,s.cancelled,CAST(coalesce(c.style,'') AS text) AS style,CAST(CASE WHEN bp.banner IS NULL THEN 0 ELSE bp.id END AS bigint) AS banner,z.range_id,z.last_range,z.problem,z.access,
 EXISTS (SELECT 1 FROM simulation_help h WHERE h.simulation_id=s.id AND h.person_id=z.person_id AND h.resolved IS NULL) AS needs_help,
 CAST(coalesce(m.observation,'') AS text) AS removal, z.retry_at,z.removal_stalled,
 CAST(p.disabled OR p.deleting OR p.lms_id IS NOT NULL OR p.invite_hash IS NOT NULL AS boolean) AS unavailable,
 CAST(coalesce(r.state,'') AS text) AS range_state
FROM simulations s JOIN scenarios sc ON sc.id=s.scenario_id JOIN blueprints bp ON bp.id=sc.blueprint_id LEFT JOIN courses c ON c.id=sc.course_id
JOIN simulation_seats z ON z.simulation_id=s.id JOIN people p ON p.id=z.person_id
LEFT JOIN ranges r ON r.id=z.range_id AND r.person_id=z.person_id
LEFT JOIN simulation_removals m ON m.range_id=z.last_range AND m.person_id=z.person_id AND m.simulation_id=z.simulation_id
ORDER BY s.id DESC;

-- name: RescheduleSimulation :execrows
UPDATE simulations SET previous_start = starts_at, starts_at = @starts_at, schedule_revision = schedule_revision + 1
WHERE id = @id AND state IN ('scheduled','preparing');

-- name: CancelSimulation :execrows
UPDATE simulations SET state = 'ended', cancelled = true
WHERE id = @id AND state IN ('scheduled','preparing');

-- name: PersonalHistory :many
-- Resolve ownership and redact withdrawn titles before search, counts and paging.
-- An equipment ID is evidence of an attempt, never a grant. No raw answers or reports.
WITH grants AS (
 SELECT assignment_id FROM assignment_people WHERE assignment_people.person_id = @person
 UNION
 SELECT ac.assignment_id FROM assignment_classes ac JOIN class_people cp ON cp.class_id = ac.class_id WHERE cp.person_id = @person
), visible AS (
 SELECT slug FROM course_settings WHERE public
 UNION
 SELECT a.slug FROM assignments a JOIN grants g ON g.assignment_id = a.id WHERE a.kind='course'
), seats AS (
 SELECT z.simulation_id, z.last_range AS equipment FROM simulation_seats z WHERE z.person_id = @person AND z.last_range > 0
 UNION ALL
 SELECT h.simulation_id, h.range_id FROM simulation_prior_ranges h WHERE h.person_id = @person
), tries AS (
 SELECT a.id, a.course_id, a.unit, a.created_at, a.graded_at, a.given_back, a.passed, a.points, a.total, a.incomplete,
        pass.attempt_id AS counted, CASE WHEN pass.attempt_id=a.id THEN a.xp ELSE 0 END AS xp,
        coalesce(nullif(a.simulation_id,0),s.simulation_id,0) AS run
 FROM attempts a LEFT JOIN seats s ON a.simulation_id=0 AND s.equipment=a.range_id
 LEFT JOIN unit_passes pass ON pass.person_id=a.person_id AND pass.course=a.course AND pass.unit=a.unit
 JOIN courses c ON c.id=a.course_id
 WHERE a.person_id = @person AND a.assignment_id IS NULL AND c.style <> 'exam'
), facts AS (
 SELECT CAST('campaign' AS text) AS kind, r.id AS ref, r.completed_at AS happened, r.title AS label,
        CAST(0 AS bigint) AS release_id, CAST('completed' AS text) AS outcome, CAST(0 AS bigint) AS evidence,
        r.assignment_id AS activity, CAST(0 AS integer) AS xp
 FROM campaign_receipts r WHERE r.person_id = @person
 UNION ALL
 SELECT 'portfolio',p.assignment_id,p.released_at,a.title,0,
        CASE WHEN strpos(p.mark,'"passed":true')>0 AND strpos(p.mark,'"complete":true')>0 THEN 'passed' ELSE 'released' END,
        0,p.assignment_id,0
 FROM campaign_portfolios p JOIN assignments a ON a.id=p.assignment_id JOIN grants g ON g.assignment_id=p.assignment_id
 WHERE p.person_id = @person AND strpos(p.mark,'"released":true')>0
 UNION ALL
 SELECT c.style,g.id,g.satisfied_at,'',c.id,'passed',0,0,0
 FROM registrations g JOIN courses c ON c.id=g.course_id
 WHERE g.person_id = @person AND g.sitting=0 AND c.style <> 'exam' AND g.satisfied_at IS NOT NULL
 UNION ALL
 SELECT 'exam',e.assignment_id,coalesce(e.signed_at,e.ended_at),'',e.course_id,
        CASE WHEN e.signed_at IS NULL THEN 'pending' ELSE e.result END,0,e.assignment_id,0
 FROM exam_takes e WHERE e.person_id = @person AND (e.ended_at IS NOT NULL OR e.signed_at IS NOT NULL) AND e.course_id IS NOT NULL
 UNION ALL
 SELECT 'simulation',s.id,s.starts_at,s.name,sc.course_id,CASE WHEN z.last_range=0 OR z.problem<>'' THEN 'unavailable' ELSE 'ungraded' END,
        coalesce((SELECT t.id FROM tries t WHERE t.run=s.id AND t.graded_at IS NOT NULL AND NOT t.given_back AND NOT t.incomplete
          ORDER BY t.passed DESC,t.points DESC,t.id LIMIT 1),(SELECT max(t.id) FROM tries t WHERE t.run=s.id),0),s.id,0
 FROM simulation_seats z JOIN simulations s ON s.id=z.simulation_id JOIN scenarios sc ON sc.id=s.scenario_id
 WHERE z.person_id = @person AND s.state='ended' AND NOT s.cancelled
  AND (z.access <> 'removed' OR z.last_range <> 0 OR EXISTS (SELECT 1 FROM tries t WHERE t.run=s.id))
 UNION ALL
 SELECT 'attempt',t.id,coalesce(t.graded_at,t.created_at),'',t.course_id,
        CASE WHEN t.given_back THEN 'returned' WHEN t.graded_at IS NULL THEN 'pending' WHEN t.passed THEN 'passed' ELSE 'unsuccessful' END,
        t.id,t.run,t.xp FROM tries t
 UNION ALL
 SELECT 'quiz',l.id,coalesce(l.settled_at,l.created_at),'',g.course_id,'graded',0,0,0
 FROM registrations g JOIN courses c ON c.id=g.course_id JOIN launches l ON l.registration_id=g.id JOIN au_sessions u ON u.launch_id=l.id
 WHERE g.person_id = @person AND g.sitting=0 AND c.style <> 'exam' AND l.mode='Normal' AND u.score IS NOT NULL
), named AS (
 SELECT f.*, f.kind || '-' || CAST(f.ref AS text) AS record_key, coalesce(c.version,0) AS edition,
   CASE WHEN f.label<>'' THEN f.label WHEN v.slug IS NOT NULL THEN c.title ELSE 'Unavailable release' END AS display_name
 FROM facts f LEFT JOIN courses c ON c.id=f.release_id LEFT JOIN visible v ON v.slug=c.slug
), matching AS (
 SELECT * FROM named n WHERE (CAST(@record AS text)='' OR n.record_key = @record)
 AND (CAST(@kind AS text)='' OR n.kind = @kind)
 AND (NOT CAST(@earned AS boolean) OR n.outcome IN ('completed','passed'))
 AND (CAST(@search AS text)='' OR strpos(lower(n.display_name),lower(@search))>0)
), part AS (
 SELECT * FROM matching ORDER BY happened DESC NULLS LAST,record_key LIMIT @take OFFSET @skip
)
SELECT CAST((SELECT count(*) FROM named) AS bigint) AS available, CAST((SELECT count(*) FROM matching) AS bigint) AS found,
 CAST(coalesce(p.record_key,'') AS text) AS record_key, CAST(coalesce(p.kind,'') AS text) AS kind,
 CAST(coalesce(p.display_name,'') AS text) AS display_name, CAST(p.happened AS timestamptz) AS happened,
 CAST(coalesce(p.outcome,'') AS text) AS outcome, CAST(coalesce(p.release_id,0) AS bigint) AS release_id,
 CAST(coalesce(p.edition,0) AS integer) AS edition, CAST(coalesce(p.evidence,0) AS bigint) AS evidence,
 CAST(coalesce(p.activity,0) AS bigint) AS activity, CAST(coalesce(p.xp,0) AS integer) AS xp,
 CAST(coalesce(t.points,0) AS integer) AS points, CAST(coalesce(t.total,0) AS integer) AS total,
 CAST(coalesce(t.given_back,false) AS boolean) AS returned, CAST(coalesce(t.passed,false) AS boolean) AS passed,
 CAST(t.graded_at AS timestamptz) AS graded_at, CAST(coalesce(u.score,0) AS double precision) AS scaled,
 CAST(CASE WHEN t.run>0 THEN coalesce((SELECT x.id FROM tries x WHERE x.run=t.run AND x.graded_at IS NOT NULL AND NOT x.given_back AND NOT x.incomplete
  ORDER BY x.passed DESC,x.points DESC,x.id LIMIT 1),0) ELSE coalesce(counted.id,0) END AS bigint) AS counted,
 CAST(coalesce((SELECT max(x.id) FROM tries x WHERE x.course_id=t.course_id AND x.unit=t.unit AND x.run=t.run),0) AS bigint) AS latest,
 CAST(coalesce(checks.results,'[]') AS text) AS checks,
 CAST(coalesce(cp.mark,'null') AS text) AS released_mark,
 CAST(CASE WHEN e.signed_at IS NOT NULL AND p.display_name<>'Unavailable release' THEN e.note ELSE '' END AS text) AS exam_note,
 CAST(CASE WHEN p.kind='simulation' THEN coalesce((SELECT c.style FROM courses c WHERE c.id=p.release_id),'') ELSE '' END AS text) AS style,
 CAST(CASE WHEN p.kind='simulation' THEN coalesce((SELECT b.id FROM simulations s JOIN scenarios sc ON sc.id=s.scenario_id JOIN blueprints b ON b.id=sc.blueprint_id WHERE s.id=p.ref AND b.banner IS NOT NULL),0) ELSE 0 END AS bigint) AS banner
FROM (SELECT 1 AS seed) seed LEFT JOIN part p ON true LEFT JOIN tries t ON t.id=p.evidence
LEFT JOIN attempts checks ON checks.id=t.id AND checks.person_id = @person
LEFT JOIN tries counted ON counted.id=t.counted AND counted.course_id=t.course_id AND counted.run=t.run
LEFT JOIN campaign_portfolios cp ON p.kind='portfolio' AND cp.assignment_id=p.activity AND cp.person_id = @person
LEFT JOIN exam_takes e ON p.kind='exam' AND e.assignment_id=p.activity AND e.person_id = @person
LEFT JOIN au_sessions u ON p.kind='quiz'  AND u.launch_id=p.ref
ORDER BY p.happened DESC NULLS LAST,p.record_key;

-- name: PersonalReceipt :many
SELECT CAST(coalesce(c.version,0) AS integer) AS version FROM campaign_receipts r
JOIN campaign_receipt_courses rc ON rc.receipt_id=r.id LEFT JOIN courses c ON c.id=rc.course_id
WHERE r.person_id = @person AND r.assignment_id = @activity ORDER BY rc.position;

-- name: LearningSources :many
-- Only the person's own Classes and direct grants. No other roster names.
SELECT g.assignment_id, g.class_id, g.class_name,
 CAST(cr.assignment_id IS NOT NULL AS boolean) AS assessed,
 CAST(coalesce(p.submission,'')<>'' AS boolean) AS submitted,
 CAST(coalesce(p.shared_feedback,'')<>'' AS boolean) AS feedback,
 CAST(coalesce(p.mark,'null') AS text) AS mark
FROM (
 SELECT ap.assignment_id, CAST(0 AS bigint) AS class_id, CAST('' AS text) AS class_name
 FROM assignment_people ap WHERE ap.person_id = @person
 UNION ALL
 SELECT ac.assignment_id, c.id, c.name FROM class_people cp JOIN assignment_classes ac ON ac.class_id=cp.class_id
 JOIN classes c ON c.id=ac.class_id WHERE cp.person_id = @person
) g LEFT JOIN campaign_rubrics cr ON cr.assignment_id=g.assignment_id
LEFT JOIN campaign_portfolios p ON p.assignment_id=cr.assignment_id AND p.person_id = @person
ORDER BY g.assignment_id,g.class_id;

-- name: PersonalStarts :many
SELECT course_id FROM course_starts WHERE person_id = $1;

-- name: LiveSeatRange :one
SELECT r.* FROM ranges r JOIN simulation_seats z ON z.range_id=r.id AND z.person_id=r.person_id
JOIN simulations s ON s.id=z.simulation_id JOIN scenarios sc ON sc.id=s.scenario_id
WHERE s.id = @simulation AND s.state='live' AND z.access='open' AND z.person_id = @person AND r.id = @equipment
AND sc.course_id = @release AND sc.unit = @activity AND r.course_id=sc.course_id AND r.unit=sc.unit AND r.blueprint_id=sc.blueprint_id;

-- name: SimulationEvidence :many
SELECT a.id,a.person_id,a.created_at,a.graded_at,a.points,a.total,a.passed,a.given_back,a.results,a.note
FROM simulation_seats z JOIN simulations s ON s.id=z.simulation_id JOIN scenarios sc ON sc.id=s.scenario_id
JOIN attempts a ON a.person_id=z.person_id AND a.course_id=sc.course_id AND a.unit=sc.unit
AND (a.simulation_id=z.simulation_id OR (a.simulation_id=0 AND (a.range_id=z.last_range OR a.range_id IN
(SELECT h.range_id FROM simulation_prior_ranges h WHERE h.person_id=z.person_id AND h.simulation_id=z.simulation_id))))
WHERE z.simulation_id = @simulation AND (CAST(@person AS bigint)=0 OR z.person_id = @person)
ORDER BY a.id DESC;

-- name: SeatGrading :one
SELECT EXISTS (SELECT 1 FROM attempts WHERE simulation_id=$1 AND person_id=$2 AND graded_at IS NULL);

-- name: SeatAction :one
SELECT * FROM attempts WHERE simulation_id=$1 AND person_id=$2 AND action=$3;

-- name: AskForHelp :execrows
INSERT INTO simulation_help (simulation_id,person_id,task,requested)
SELECT s.id,z.person_id,CAST(@task AS text),CAST(@at AS timestamptz)
FROM simulations s JOIN simulation_seats z ON z.simulation_id=s.id
WHERE s.id = @simulation AND z.person_id = @person AND z.access = 'open' AND s.state <> 'ended'
ON CONFLICT(simulation_id,person_id) DO UPDATE SET task=excluded.task,requested=excluded.requested,acknowledged=NULL,resolved=NULL
WHERE simulation_help.resolved IS NOT NULL AND simulation_help.requested < excluded.requested;

-- name: RespondToHelp :execrows
UPDATE simulation_help SET acknowledged=coalesce(acknowledged,CAST(@at AS timestamptz)),
 resolved=CASE WHEN CAST(@resolve AS boolean) THEN CAST(@at AS timestamptz) ELSE resolved END
WHERE simulation_id = @simulation AND person_id = @person AND requested = @requested AND resolved IS NULL
AND (acknowledged IS NULL OR CAST(@resolve AS boolean))
AND EXISTS (SELECT 1 FROM simulations s WHERE s.id = @simulation AND s.state <> 'ended');

-- name: ReleaseSimulationFeedback :execrows
UPDATE simulation_seats SET feedback = @feedback, reviewed_at=CAST(@at AS timestamptz)
WHERE simulation_id = @simulation AND person_id = @person AND feedback = @previous
AND EXISTS (SELECT 1 FROM simulations s JOIN scenarios sc ON s.scenario_id=sc.id
WHERE s.id = @simulation AND s.state='ended' AND NOT s.cancelled AND sc.course_id<>0);

-- name: SimulationPlace :one
-- Only the participant's position is public. Equal scores share a place.
SELECT count(*) FROM (
 SELECT DISTINCT person_id FROM attempts
 WHERE simulation_id = @simulation AND graded_at IS NOT NULL AND NOT given_back AND NOT incomplete
 AND (passed AND NOT CAST(@passed AS boolean) OR passed = @passed AND points > @points)
) ahead;

-- name: SimulationGuide :one
SELECT sc.guide FROM scenarios sc JOIN simulations s ON sc.id=s.scenario_id
WHERE s.id = @simulation AND sc.guide <> '';

-- Organizations and Work Roles.

-- name: ListOrganizations :many
SELECT * FROM organizations ORDER BY key;

-- name: GetOrganization :one
SELECT * FROM organizations WHERE id = $1;

-- name: CreateOrganization :one
INSERT INTO organizations (parent_id, name, key, description) VALUES ($1, $2, $3, $4) RETURNING id;

-- name: ChangeOrganization :execrows
UPDATE organizations SET name = @name, key = @key, description = @description WHERE id = @id;

-- name: RetireOrganization :execrows
-- Retires an Organization or a team, or with no time brings it back.
UPDATE organizations SET retired_at = sqlc.narg(retired_at) WHERE id = @id;

-- name: OwnedOrganizations :many
-- The Organizations and teams a person is named an Owner of, those not retired. They run every team in these too.
SELECT m.organization_id FROM organization_people m JOIN organizations o ON o.id = m.organization_id
WHERE m.person_id = $1 AND m.owner AND o.retired_at IS NULL;

-- name: TrainedRoles :many
-- The Work Roles a person is a trainer of, those in use.
SELECT w.id, w.organization_id FROM work_role_trainers t JOIN work_roles w ON w.id = t.work_role_id JOIN organizations o ON o.id = w.organization_id
WHERE t.person_id = $1 AND w.archived_at IS NULL AND o.retired_at IS NULL;

-- name: ListOrganizationPeople :many
-- Who belongs to one Organization, or with 0 to any of them.
SELECT m.organization_id, m.owner, p.id, p.email, p.name, p.avatar, p.disabled, p.deleting, CAST(p.invite_hash IS NOT NULL AS boolean) AS invited
FROM organization_people m JOIN people p ON p.id = m.person_id
WHERE CAST(@organization_id AS bigint) = 0 OR m.organization_id = @organization_id ORDER BY p.email, m.organization_id;

-- name: GetOrganizationPerson :one
SELECT * FROM organization_people WHERE organization_id = $1 AND person_id = $2;

-- name: CountOwners :one
-- The Owners of an Organization who can sign in.
SELECT count(*) FROM organization_people m JOIN people p ON p.id = m.person_id
WHERE m.organization_id = $1 AND m.owner AND NOT p.disabled AND NOT p.deleting;

-- name: AddOrganizationPerson :execrows
-- Nobody being deleted joins one, nor an account of another LMS.
INSERT INTO organization_people (organization_id, person_id) SELECT CAST(@organization_id AS bigint), p.id FROM people p
WHERE p.id = @person_id AND NOT p.deleting AND p.lms_id IS NULL
ON CONFLICT (organization_id, person_id) DO NOTHING;

-- name: SetOwner :execrows
UPDATE organization_people SET owner = $3 WHERE organization_id = $1 AND person_id = $2;

-- name: RemoveOrganizationPerson :execrows
DELETE FROM organization_people WHERE organization_id = $1 AND person_id = $2;

-- name: RemoveOrganizationTrainer :execrows
-- Who leaves an Organization or a team trains none of its Work Roles.
DELETE FROM work_role_trainers WHERE person_id = @person_id
    AND work_role_id IN (SELECT w.id FROM work_roles w WHERE w.organization_id = @organization_id);

-- name: ListWorkRoles :many
-- The Work Roles of one Organization, or with 0 of all.
SELECT * FROM work_roles WHERE CAST(@organization_id AS bigint) = 0 OR organization_id = @organization_id
ORDER BY key, coalesce((SELECT l.place FROM proficiency_levels l WHERE l.id = work_roles.level_id), -1), id;

-- name: GetWorkRole :one
SELECT * FROM work_roles WHERE id = $1;

-- name: CreateWorkRole :one
INSERT INTO work_roles (organization_id, level_id, name, key, description, category, kind) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id;

-- name: RenameWorkRoles :exec
-- The other levels of a Work Role keep its name, description and category.
UPDATE work_roles SET name = @name, key = @key, description = @description, category = @category, revision = revision + 1 WHERE organization_id = @organization_id AND key = @was AND id <> @id;

-- name: ListLevels :many
-- The proficiency levels of each Organization, the lowest first.
SELECT * FROM proficiency_levels ORDER BY organization_id, place, id;

-- name: AddLevel :one
INSERT INTO proficiency_levels (organization_id, name, key, place) VALUES ($1, $2, $3, $4) RETURNING id;

-- name: ChangeLevel :exec
UPDATE proficiency_levels SET name = @name, key = @key, place = @place WHERE id = @id;

-- name: RemoveLevel :exec
DELETE FROM proficiency_levels WHERE id = $1;

-- name: ChangeWorkRole :execrows
UPDATE work_roles SET name = @name, key = @key, description = @description, category = @category, archived_at = sqlc.narg(archived_at), revision = revision + 1
WHERE id = @id AND revision = @base;

-- name: ListTrainers :many
-- The trainers of the Work Roles of one Organization, or with 0 of all.
SELECT t.work_role_id, w.organization_id, p.id, p.email, p.name, p.avatar, p.disabled, p.deleting FROM work_role_trainers t
JOIN work_roles w ON w.id = t.work_role_id JOIN people p ON p.id = t.person_id
WHERE CAST(@organization_id AS bigint) = 0 OR w.organization_id = @organization_id ORDER BY p.email, w.key;

-- name: AddTrainer :execrows
INSERT INTO work_role_trainers (work_role_id, person_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: RemoveTrainer :execrows
DELETE FROM work_role_trainers WHERE work_role_id = $1 AND person_id = $2;

-- name: ListRolePeople :many
-- Everyone who has or had a Work Role of an Organization, or with 0 of any.
SELECT r.id AS role_person_id, r.work_role_id, w.organization_id, r.state, r.revision, r.skillbook, r.qualified_at, r.certified_at, p.id, p.email, p.name, p.avatar, p.disabled, p.deleting
FROM work_role_people r JOIN work_roles w ON w.id = r.work_role_id JOIN people p ON p.id = r.person_id
WHERE CAST(@organization_id AS bigint) = 0 OR w.organization_id = @organization_id ORDER BY p.email, w.key;

-- name: GetRolePerson :one
SELECT * FROM work_role_people WHERE work_role_id = $1 AND person_id = $2;

-- name: AddRolePerson :one
INSERT INTO work_role_people (work_role_id, person_id, state) VALUES ($1, $2, $3) RETURNING id;

-- name: SetRolePersonState :execrows
UPDATE work_role_people SET state = @state, revision = revision + 1 WHERE id = @id AND revision = @base;

-- name: AddRoleEvent :exec
INSERT INTO work_role_events (role_person_id, kind, by_id, at, reason) VALUES ($1, $2, $3, $4, $5);

-- name: ListRoleEvents :many
-- What was decided in the Work Roles of an Organization, the last first. With person_id only about them.
SELECT e.id, r.work_role_id, r.person_id, e.kind, e.at, e.reason, CAST(coalesce(b.id, 0) AS bigint) AS by_id, CAST(coalesce(b.email, '') AS text) AS by_email, CAST(coalesce(b.name, '') AS text) AS by_name
FROM work_role_events e JOIN work_role_people r ON r.id = e.role_person_id JOIN work_roles w ON w.id = r.work_role_id
LEFT JOIN people b ON b.id = e.by_id
WHERE (CAST(@organization_id AS bigint) = 0 OR w.organization_id = @organization_id) AND (CAST(@person_id AS bigint) = 0 OR r.person_id = @person_id)
ORDER BY e.id DESC LIMIT @max;

-- name: LastRoleEvents :many
-- The last decision about each person in each Work Role of an Organization, or with 0 of all.
SELECT r.work_role_id, r.person_id, e.kind, e.at, e.reason, CAST(coalesce(b.email, '') AS text) AS by_email, CAST(coalesce(b.name, '') AS text) AS by_name
FROM work_role_people r JOIN work_roles w ON w.id = r.work_role_id
JOIN work_role_events e ON e.id = (SELECT max(x.id) FROM work_role_events x WHERE x.role_person_id = r.id)
LEFT JOIN people b ON b.id = e.by_id
WHERE (CAST(@organization_id AS bigint) = 0 OR w.organization_id = @organization_id) AND (CAST(@person_id AS bigint) = 0 OR r.person_id = @person_id);

-- name: RolesOf :many
-- What one person has, had or asked for in the Work Roles in use.
SELECT * FROM work_role_people WHERE person_id = $1;

-- name: OrganizationsOf :many
-- The Organizations a person belongs to, those not retired.
SELECT o.* FROM organizations o JOIN organization_people m ON m.organization_id = o.id
WHERE m.person_id = $1 AND o.retired_at IS NULL ORDER BY o.key;

-- name: PipelineScenarios :many
-- The Simulations of the pipeline of a Work Role, or with 0 of all.
SELECT * FROM work_role_scenarios WHERE CAST(@work_role_id AS bigint) = 0 OR work_role_id = @work_role_id ORDER BY work_role_id, scenario_id;

-- name: AddPipelineScenario :exec
INSERT INTO work_role_scenarios (work_role_id, scenario_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: ClearPipelineScenarios :exec
DELETE FROM work_role_scenarios WHERE work_role_id = $1;

-- name: SetPipeline :execrows
UPDATE work_roles SET path_id = sqlc.narg(path_id), builds_on = sqlc.narg(builds_on), revision = revision + 1 WHERE id = @id AND revision = @base;

-- name: ListPersonRuns :many
-- The Simulations a person takes or took part in, or with 0 everybody, those cancelled left out.
SELECT z.person_id, z.simulation_id, s.scenario_id, s.name, s.state, s.starts_at, z.access, z.last_range, z.approved_at FROM simulation_seats z JOIN simulations s ON s.id = z.simulation_id
WHERE NOT s.cancelled AND (CAST(@person_id AS bigint) = 0 OR z.person_id = @person_id) ORDER BY s.starts_at DESC, s.id DESC;

-- name: ApproveSeat :execrows
-- Only what somebody did with equipment of their own can be approved.
UPDATE simulation_seats SET approved_at = sqlc.narg(approved_at), approved_by = sqlc.narg(approved_by)
WHERE simulation_id = @simulation_id AND person_id = @person_id AND last_range <> 0 AND (approved_at IS NULL) = CAST(@fresh AS boolean)
AND EXISTS (SELECT 1 FROM simulations s WHERE s.id = @simulation_id AND s.state IN ('live', 'ended') AND NOT s.cancelled);

-- name: Unqualified :many
-- Who is in a Work Role in use that has a pipeline and is not Qualified yet: one person or with 0 all, in one role or with 0 all.
SELECT r.id, r.work_role_id, r.person_id FROM work_role_people r JOIN work_roles w ON w.id = r.work_role_id
WHERE r.state = 'active' AND r.qualified_at IS NULL AND w.archived_at IS NULL
AND (w.path_id IS NOT NULL OR EXISTS (SELECT 1 FROM work_role_scenarios s WHERE s.work_role_id = w.id))
AND (CAST(@person_id AS bigint) = 0 OR r.person_id = @person_id) AND (CAST(@work_role_id AS bigint) = 0 OR r.work_role_id = @work_role_id) ORDER BY r.id;

-- name: Qualify :execrows
-- Once: what changes later leaves the day as it is.
UPDATE work_role_people SET qualified_at = @at, revision = revision + 1 WHERE id = @id AND state = 'active' AND qualified_at IS NULL;

-- name: BookVersions :many
-- The versions of the Skillbook of a Work Role, or with 0 of all, the newest first.
SELECT v.*, CAST(coalesce(p.email, '') AS text) AS by_email, CAST(coalesce(p.name, '') AS text) AS by_name,
    CAST(coalesce(x.email, '') AS text) AS sent_email, CAST(coalesce(x.name, '') AS text) AS sent_name, CAST(coalesce(x.avatar, '') AS text) AS sent_avatar
FROM skillbook_versions v LEFT JOIN people p ON p.id = v.published_by LEFT JOIN people x ON x.id = v.sent_by
WHERE CAST(@work_role_id AS bigint) = 0 OR v.work_role_id = @work_role_id ORDER BY v.work_role_id, v.number DESC;

-- name: BookLines :many
-- The line items of one version in their order, also those it removed.
SELECT l.*, CAST(coalesce(p.email, '') AS text) AS by_email, CAST(coalesce(p.name, '') AS text) AS by_name FROM skillbook_lines l LEFT JOIN people p ON p.id = l.changed_by
WHERE l.version_id = $1 ORDER BY l.position, l.item_id;

-- name: BookEditors :many
SELECT e.version_id, p.id, p.email, p.name, p.avatar FROM skillbook_editors e JOIN people p ON p.id = e.person_id JOIN skillbook_versions v ON v.id = e.version_id
WHERE v.state IN ('draft', 'review') ORDER BY e.version_id, p.email;

-- name: AddBookEditor :exec
INSERT INTO skillbook_editors (version_id, person_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: PrepareBook :one
INSERT INTO skillbook_versions (work_role_id, number, state, intro) VALUES ($1, $2, 'draft', $3) RETURNING id;

-- name: CopyBookLines :exec
-- The next version starts as the one in use, without what that removed.
INSERT INTO skillbook_lines (version_id, item_id, position, section, text, meaning, scenario_id, revision)
SELECT CAST(@to_version AS bigint), l.item_id, l.position, l.section, l.text, l.meaning, l.scenario_id, l.revision FROM skillbook_lines l WHERE l.version_id = @from_version AND NOT l.removed;

-- name: AddBookItem :one
INSERT INTO skillbook_items (work_role_id) VALUES ($1) RETURNING id;

-- name: AddBookLine :exec
INSERT INTO skillbook_lines (version_id, item_id, position, section, text, scenario_id, changed_by, reason) VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: ChangeBookLine :exec
UPDATE skillbook_lines SET section = @section, text = @text, meaning = @meaning, scenario_id = sqlc.narg(scenario_id), removed = @removed, changed_by = sqlc.narg(changed_by), reason = @reason, revision = revision + 1
WHERE version_id = @version_id AND item_id = @item_id;

-- name: PlaceBookLine :exec
UPDATE skillbook_lines SET position = @position WHERE version_id = @version_id AND item_id = @item_id AND position <> @position;

-- name: DropBookLine :exec
DELETE FROM skillbook_lines WHERE version_id = $1 AND item_id = $2;

-- name: DropLooseItems :exec
-- Line items that no version has.
DELETE FROM skillbook_items WHERE work_role_id = $1 AND NOT EXISTS (SELECT 1 FROM skillbook_lines l WHERE l.item_id = skillbook_items.id);

-- name: SetBookIntro :exec
UPDATE skillbook_versions SET intro = $2 WHERE id = $1;

-- name: TouchBook :exec
UPDATE skillbook_versions SET revision = revision + 1 WHERE id = $1;

-- name: MoveBook :execrows
-- Sends a version to be approved, or back.
UPDATE skillbook_versions SET state = @state, returned = @returned, sent_at = sqlc.narg(sent_at), sent_by = sqlc.narg(sent_by), revision = revision + 1 WHERE id = @id AND revision = @base AND state = @was;

-- name: ReplaceBook :exec
UPDATE skillbook_versions SET state = 'replaced' WHERE work_role_id = $1 AND state = 'published';

-- name: PublishBook :execrows
UPDATE skillbook_versions SET state = 'published', published_at = @at, published_by = @by_id, revision = revision + 1 WHERE id = @id AND revision = @base AND state = 'review';

-- name: DropBook :execrows
DELETE FROM skillbook_versions WHERE id = @id AND revision = @base AND state IN ('draft', 'review');

-- name: BookStandings :many
-- How many line items of their Skillbook each person in a Work Role has signed: of the version they submitted, else of the one
-- in use. Of one Work Role and one person, or with 0 of all.
SELECT r.id, v.id AS version_id, v.number, count(*) AS items, count(s.id) AS signed
FROM work_role_people r JOIN skillbook_versions v ON v.id = coalesce(r.version_id, (SELECT p.id FROM skillbook_versions p WHERE p.work_role_id = r.work_role_id AND p.state = 'published'))
JOIN skillbook_lines l ON l.version_id = v.id AND NOT l.removed
LEFT JOIN skillbook_signatures s ON s.role_person_id = r.id AND s.item_id = l.item_id AND s.meaning = l.meaning AND s.withdrawn_at IS NULL
WHERE (CAST(@work_role_id AS bigint) = 0 OR r.work_role_id = @work_role_id) AND (CAST(@person_id AS bigint) = 0 OR r.person_id = @person_id)
GROUP BY r.id, v.id, v.number;

-- name: BookSignatures :many
-- Every signature somebody has in a Work Role, also those withdrawn, the last first.
SELECT s.*, CAST(coalesce(p.email, '') AS text) AS by_email, CAST(coalesce(p.name, '') AS text) AS by_name, CAST(coalesce(p.avatar, '') AS text) AS by_avatar,
    CAST(coalesce(x.email, '') AS text) AS withdrawn_email, CAST(coalesce(x.name, '') AS text) AS withdrawn_name, CAST(coalesce(m.name, '') AS text) AS simulation
FROM skillbook_signatures s LEFT JOIN people p ON p.id = s.signed_by LEFT JOIN people x ON x.id = s.withdrawn_by LEFT JOIN simulations m ON m.id = s.simulation_id
WHERE s.role_person_id = $1 ORDER BY s.id DESC;

-- name: PartwaySignatures :many
-- What counts for whoever has the Skillbook of a Work Role open.
SELECT s.role_person_id, s.item_id, s.meaning FROM skillbook_signatures s JOIN work_role_people r ON r.id = s.role_person_id
WHERE r.work_role_id = $1 AND r.state = 'active' AND r.skillbook = 'open' AND s.withdrawn_at IS NULL;

-- name: SignItem :execrows
-- Once for what an item asks: whoever signs at the same moment changes nothing.
INSERT INTO skillbook_signatures (role_person_id, item_id, meaning, signed_by, signed_at, note, simulation_id) VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (role_person_id, item_id, meaning) WHERE withdrawn_at IS NULL DO NOTHING;

-- name: WithdrawSignature :execrows
UPDATE skillbook_signatures SET withdrawn_at = @at, withdrawn_by = @by_id, withdrawn_reason = @reason WHERE id = @id AND role_person_id = @role_person_id AND withdrawn_at IS NULL;

-- name: BookPeople :many
-- Where everybody in a Work Role is with its Skillbook.
SELECT r.id, r.person_id, r.skillbook FROM work_role_people r WHERE r.work_role_id = $1 AND r.state = 'active' AND r.skillbook IN ('open', 'submitted', 'certified') ORDER BY r.id;

-- name: TrainsRole :one
-- Whether somebody is ticked as a trainer of a Work Role, whatever else they may do.
SELECT CAST(EXISTS (SELECT 1 FROM work_role_trainers t WHERE t.work_role_id = $1 AND t.person_id = $2) AS boolean);

-- name: SetSkillbook :execrows
-- The Skillbook of somebody in a Work Role: asked for, open, submitted on a version, sent back or certified.
UPDATE work_role_people SET skillbook = @skillbook, version_id = sqlc.narg(version_id), certified_at = sqlc.narg(certified_at), revision = revision + 1
WHERE id = @id AND revision = @base AND state = 'active' AND skillbook = @was;

-- name: TouchRolePerson :exec
UPDATE work_role_people SET revision = revision + 1 WHERE id = $1;

-- name: ListTargets :many
-- How many people each team needs in each Work Role, itself.
SELECT * FROM readiness_targets ORDER BY organization_id, work_role_id;

-- name: SetTarget :exec
INSERT INTO readiness_targets (organization_id, work_role_id, needs) VALUES ($1, $2, $3) ON CONFLICT (organization_id, work_role_id) DO UPDATE SET needs = excluded.needs;

-- name: ClearTarget :exec
DELETE FROM readiness_targets WHERE organization_id = $1 AND work_role_id = $2;

-- The example teams that come with Guildhall.

-- name: MarkExample :exec
UPDATE organizations SET example = $2 WHERE id = $1;

-- name: AddExamplePart :exec
INSERT INTO organization_example_parts (organization_id, path_id, scenario_id) VALUES ($1, $2, $3);

-- name: ListExampleParts :many
SELECT * FROM organization_example_parts ORDER BY id;

-- name: TeamsInUse :many
-- What else keeps a team or one of its Work Roles: its Classes, and the Simulations its trainers run.
SELECT CAST(c.organization_id AS bigint) AS organization_id, 'class' AS kind FROM classes c WHERE c.organization_id IS NOT NULL
UNION ALL SELECT w.organization_id, 'simulation' AS kind FROM simulations s JOIN work_roles w ON w.id = s.work_role_id;

-- name: DropSkillbooks :exec
-- Only of an example that nobody joined: a signature or a place in the Work Role holds what it is of.
DELETE FROM skillbook_versions WHERE work_role_id = $1;

-- name: DropWorkRole :execrows
DELETE FROM work_roles WHERE id = $1;

-- name: DropExample :execrows
DELETE FROM organizations WHERE organizations.id = $1 AND example <> '' AND NOT EXISTS (SELECT 1 FROM organization_people m WHERE m.organization_id = organizations.id);

-- name: DropUnusedPath :exec
-- Only one as the example published it.
DELETE FROM study_paths WHERE study_paths.id = $1 AND revision = 2 AND NOT EXISTS (SELECT 1 FROM work_roles w WHERE w.path_id = study_paths.id)
    AND NOT EXISTS (SELECT 1 FROM organization_example_parts x WHERE x.path_id = study_paths.id);

-- name: DropUnusedScenario :exec
DELETE FROM scenarios WHERE scenarios.id = $1 AND NOT EXISTS (SELECT 1 FROM simulations s WHERE s.scenario_id = scenarios.id)
    AND NOT EXISTS (SELECT 1 FROM work_role_scenarios w WHERE w.scenario_id = scenarios.id)
    AND NOT EXISTS (SELECT 1 FROM skillbook_lines l WHERE l.scenario_id = scenarios.id)
    AND NOT EXISTS (SELECT 1 FROM scenarios n WHERE n.previous = scenarios.id)
    AND NOT EXISTS (SELECT 1 FROM organization_example_parts x WHERE x.scenario_id = scenarios.id);
