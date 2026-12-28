# Forms

The extension `com.ctoup.forms` of Office: people answer a form, on a public page, on a website, in Office or in a meeting. Each answer is a card on the board of a team, or only kept to be read, and the page adds them up. Whoever asked follows their request by a private link, and the team writes to them from the card (the app `ctoup_forms_request`). A question fills a field of the board, or is one of the form's own, and its answer is then in the description of the card.

To use it: [Make a form](docs/make-a-form.md), then [Read the answers of a form](docs/read-the-answers-of-a-form.md).

| Who answers | Where | Who they are |
| --- | --- | --- |
| Anybody | The public page, and in a frame of the websites its author listed (`embed.js`, `frame.js`) | An email address that nobody checks |
| Members, or some teams | The page Forms | What Office says of them (`run.By`, `run.Person`), never what the page sends |
| Whoever is in a meeting | The app `ctoup_forms_meeting` | The same; a guest has the name they typed |

## Run it

1. Make a database, and a role with a schema of its own:

   ```sql
   CREATE ROLE ctoup_forms LOGIN PASSWORD '…' CONNECTION LIMIT 10;
   CREATE DATABASE extensions;
   \c extensions
   CREATE SCHEMA ctoup_forms AUTHORIZATION ctoup_forms;
   ALTER ROLE ctoup_forms IN DATABASE extensions SET search_path = ctoup_forms;
   ```

2. Start the service:

   ```bash
   OFFICE_URL='http://localhost:7001' OFFICE_EXT_DEV=1 PORT=7112 \
   DATABASE_URL='postgres://ctoup_forms:…@127.0.0.1:5432/extensions' \
   ENCRYPTION_KEY="$(openssl rand -hex 32)" go run .
   ```

   Check: `curl http://127.0.0.1:7112/healthz` answers the version of `extension.json`.

3. Build the page with `make install` and `make pack`, and add `extension.zip` in **Organization › Extensions**.
   Check: **Forms** is in the menu of the team.

On a server: `docker network create extensions`, `docker build -t forms .`, then `IMAGE=forms PORT=7112 docker compose up -d`, with the variables below.

## Configure

| Variable | Is |
| --- | --- |
| `OFFICE_URL` | The Offices it answers, separated by commas: `https://acme.office.example` or `https://*.office.example` |
| `DATABASE_URL` | Its own role |
| `ENCRYPTION_KEY` | 64 hexadecimal digits. Keep it: it also signs the hashes of who sent |
| `PORT` | 8080 when empty |

> Note: the web server before it must not log the paths under `/public/` (`access_log off` in nginx): a private link is in them. This service logs none.

> Note: a form is given out at `/go/forms/<form>` on the address of the organization, and Office sends the visitor here.

> Note: the web server before it must set `X-Real-IP` itself: the ceiling of a network counts on it. For files, it must take 151 MB under `/public/` (`client_max_body_size 151m` in nginx); under that, the page says that the answer was not sent, and keeps it.

> Note: a page in a website asks for two addresses at `/go/`, the script and the form. Office takes 60 a minute from one network.

## Work on it

`make` alone lists every command.

1. Run `make install`.
2. Run `OFFICE_EXT_TEST_DSN='postgres://role:…@127.0.0.1/db' make test`.
   Check: `0 problems`, then `ok` for the service.
3. Run `make test-browser`, with the same variable.
   Check: it says `passed` for both browsers.

> Note: the tests drop every `ctoup_forms_*` table of that role's schema. Give them a database to throw away.

## Release a version

1. Raise `version` in `extension.json` and `package.json`.
2. Push. Check: **test** is green under **Actions**.
3. Deploy the service: *On a server*, above.
4. Run `make submit OFFICE=<address of your Office>`, and paste the provider's key, or have it in `OFFICE_PROVIDER_KEY`.
   Check: it prints `Submitted:`.

> Note: to give the address once for all: `git config office.address <address>`. Without `make`, as on Windows, `package.json` has the same commands: `npm run submit`.

## Limits

| What | Limit | Over it |
| --- | --- | --- |
| Title, introduction, thank-you message | 100, 1,000 and 500 characters (`maxTitle`, `maxIntro`, `maxThanks`) | Refused, kept on the page |
| Questions of a form | 100 (`maxQuestions`) | Refused |
| A question, its help text | 200 and 500 characters (`maxLabel`, `maxHelp`) | Refused, kept on the page |
| Choices of a question; lines and answers of a grid | 50; 20 and 10 (`maxChoices`, `maxRows`, `maxColumns`) | Refused, kept on the page |
| A choice, a line, the words at an end of a scale | 200, 200 and 40 characters (`maxChoice`, `maxEnd`) | Refused, kept on the page |
| A scale; the bounds of a number | From 0 or 1 to 10 (`maxScale`); 1,000,000,000,000,000 either side (`maxBound`) | Refused |
| A form, all its words | 50 KB (`maxForm`) | Refused, kept on the page |
| Forms of a team | 100 (`maxForms`) | Refused |
| A short text, a long text, a text field of the board | 200, 4,000 and 500 characters (`maxShort`, `maxLong`, `maxText`) | Refused beside the question, kept |
| An email address, a phone number, a link, a number as typed | 254, 30, 1,000 and 30 characters (`maxAddress`, `maxPhone`, `maxLink`, `maxTypedNumber`) | Refused beside the question, kept |
| Conditions of a question; the text of one | 10; 200 characters (`maxRules`, `maxRuleValue`) | Refused, kept on the page |
| A condition on a question that is not above | None: so no two questions wait for each other | Refused |
| Files of an answer; one file; its name | 5; 25 MB; 180 characters (`maxFiles`, `maxFile`, `maxFileName`) | Refused beside the question, when it is picked for the size; the answers and the other files stay |
| The kinds of files | PNG, JPEG, WebP, GIF, PDF, Word, Excel, text, CSV and ZIP, told by their bytes (`fileTypes`): no program, macro or web page | Refused beside the question |
| The files of an organization that wait for their card | 500 MB (`maxFilesWaiting`) | Refused with when to try again, kept, counted for the author |
| Choices picked in one question of the board | 20 (`maxPicked`) | Refused, kept |
| An answer, all its values | 15 KB, and 12,000 characters in the description of the card (`maxAnswer`, `maxQuoted`) | Refused, kept |
| An answer as a browser sends it | 1 MB without its files, 151 MB with them (`maxSent`, `maxBody`) | Refused; Back shows what was typed |
| The time to send one; answers with files read at once | 15 minutes, never 30 seconds of silence; 30 (`sendLimit`, `silence`, `atOnceSent`) | Refused; what was typed stays |
| Answers | 5 an hour from one email address, 60 an hour from one network, 200 a day for an organization; 5 an hour from a member or a guest, and 2,000 a day of theirs (`ceilings`, `maxInsideADay`) | Refused with when to try again, kept, counted for the author |

| What a closed form says, and whom to ask | 500 and 200 characters (`maxClosing`, `maxContact`) | Refused, kept on the page |
| The number of answers that closes a form; its closing date | 1 to 10,000; 10 years ahead (`maxAnswers`, `farthestClose`) | Refused, kept on the page |
| The name of a state of a request | 40 characters (`maxState`) | Refused, kept on the page |
| Teams that answer, beside the form's own | 20 (`maxTeams`) | Refused |
| Websites that show a form; the address of one | 10; an `https` origin of 200 characters (`maxSites`, `maxSite`) | Refused, kept on the page |
| Answers to an anonymous form that are read | 5 at least, then 5 more at a time (`group`), and no fewer to close it | It says that there are fewer than 5, not how many |
| Forms offered under **To answer** | 100 (`maxToAnswer`) | The others are in the search |
| Forms in a meeting | One, without files; 30 days (`meetingDays`) | The next one takes its place |
| A message of a request | 2,000 characters; 10 a day from each side; 200 in all (`maxMessage`, `maxMessagesDay`, `maxMessages`) | Refused beside the text, or on the card, kept |
| Answers kept for later | The lengths of an answer, 12,000 characters in all (`maxQuoted`), no file; 20 a day from one network and 200 for a form (`maxDraftsNetwork`, `maxDraftsForm`) | Refused, kept on the page |
| A private link | 14 days for answers kept for later (`draftDays`); for a request, 90 days after it is done (`followDays`), never longer than its answer is kept | The same words for a link that is wrong, ended or erased |
| A summary; one export | The latest 10,000 answers (`maxSummed`), and 20 MB of text for the export (`maxExport`) | It says how many it has; the next ones are in another file |
| Answers read at once | 20 (`atOnceRead`); fewer, then shorter, for an AI agent, which gets 16 KB | It says that more follow, or that texts are shortened |

> Note: the page Forms saves what is typed by itself, in few changes: Office takes 300 an hour from one person. The first 200 of an hour go at most every 5 seconds, the next ones every 40 seconds, or with **Save now** (`panel/src/draft.ts`).

> Note: a save sends only what changed. Two people who edit one form keep each other's questions; for the same text, the last one saved stays.

## What it keeps

| What | Until |
| --- | --- |
| A form | Somebody deletes it, or the extension's data is erased |
| What a visitor wrote | 30 days, 1 year or until erased, as its author set; 1 year at first. Sooner when somebody of the team erases it by email address, or deletes the form. The hourly work erases it, never before its card is made |
| A file | Its card has it, in seconds; 30 days at most (`fileLast`). No address of the service gives it back |
| An answer that is not sent | Nowhere: it is lost when the page is closed, unless its visitor selects **Continue later**: 14 days, or until it is sent or erased |
| Where a request is, and its messages | Its private link ends, or the answer is erased. The card keeps its own copy |
| A private link | Never: only the SHA-256 of its token, 128 bits |
| A hash of the email address and of the network, or of the id of a member or guest, made with `ENCRYPTION_KEY` | A day. Never for an anonymous form: who sent is counted in memory, for an hour |
| Who a member is: their id, name and email address | As what they wrote. Never for an anonymous form |
| Which form is in a meeting, and who put it there | 30 days |
| That an answer came, when, and its card | The form is deleted. Erasing answers does not open a form again |
| How many were refused, by day and reason | The form is deleted |

An anonymous answer has what was written, its day, and a random id: nothing says in which order they came. Its commands have `"forget": true`, so Office keeps no run of who sent it. The open page is not told that one came, and one that nobody read is read with four others at least (`readTogether`).

No cookie, no script of anybody else, no address in the logs. Robots are stopped by a hidden field, a signed mark in the page, and the time it took to fill it in.

A card says that a stranger wrote its values, and that an AI agent reads them as data. The command that reads answers gives what they wrote under `quoted`.

Who reads the answers: Office runs the page Forms for the members of its team only. For anybody else, an AI agent first, the service asks Office for the board as that person, and refuses when Office does.

## License

AGPLv3: see [LICENSE](LICENSE). Copyright (C) 2026 CTO UP.
