# Forms

The extension `com.ctoup.forms` of Office: people without an account answer a public form, and each answer is a card on the board of a team, with its values in the board's fields.

To use it: [Receive requests with a form](docs/receive-requests-with-a-form.md).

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

3. Build the page with `npm install` and `npm run pack`, and add `extension.zip` in **Organization › Extensions**.
   Check: **Forms** is in the menu of the team.

On a server: `docker network create extensions`, `docker build -t forms .`, then `IMAGE=forms PORT=7112 docker compose up -d`, with the variables below.

## Configure

| Variable | Is |
| --- | --- |
| `OFFICE_URL` | The Offices it answers, separated by commas: `https://acme.office.example` or `https://*.office.example` |
| `DATABASE_URL` | Its own role |
| `ENCRYPTION_KEY` | 64 hexadecimal digits. Keep it: it also signs the hashes of who sent |
| `PORT` | 8080 when empty |

> Note: a form is given out at `/go/forms/<form>` on the address of the organization, and Office sends the visitor here.

> Note: the web server before it must set `X-Real-IP` itself: the ceiling of a network counts on it.

## Test

```bash
npm test                 # types, the page Forms, its build, and extension.json
npm run test:browser     # Chromium and WebKit; needs OFFICE_EXT_TEST_DSN
OFFICE_EXT_TEST_DSN='postgres://role:…@127.0.0.1/db' go test -count=1 ./...
```

> Note: the tests drop every `ctoup_forms_*` table of that role's schema. Give them a database to throw away.

## Limits

| What | Limit | Over it |
| --- | --- | --- |
| Title, introduction, thank-you message | 100, 1,000 and 500 characters (`maxTitle`, `maxIntro`, `maxThanks`) | Refused, kept on the page |
| Questions of a form | 20 (`maxQuestions`) | Refused |
| Forms of a team | 100 (`maxForms`) | Refused |
| A text, a number as typed, an email address | 500, 30 and 254 characters (`maxText`, `maxTypedNumber`, `maxAddress`) | Refused beside the question, kept |
| Choices picked in one question | 20 (`maxPicked`) | Refused, kept |
| An answer, all its values | 15 KB (`maxAnswer`) | Refused, kept |
| An answer as a browser sends it | 1 MB (`maxSent`) | Refused; Back shows what was typed |
| Answers | 5 an hour from one email address, 60 an hour from one network, 200 a day for an organization (`ceilings`) | Refused with when to try again, kept, counted for the author |

## What it keeps

| What | Until |
| --- | --- |
| A form | Somebody deletes it, or the extension's data is erased |
| What a visitor wrote | Its card is made, in seconds; when Office is away, until it is back |
| A hash of the email address and of the network, made with `ENCRYPTION_KEY` | A day |
| That an answer came, when, and its card | The form is deleted |
| How many were refused, by day and reason | The form is deleted |

No cookie, no script of anybody else, no address in the logs. Robots are stopped by a hidden field, a signed mark in the page, and the time it took to fill it in.

A card says that a stranger wrote its values, and that an AI agent reads them as data.

## License

AGPLv3: see [LICENSE](LICENSE). Copyright (C) 2026 CTO UP.
