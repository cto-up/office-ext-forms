# Make a form

**When:** people ask your team for something, with or without an account, and you want each request as a card.

**Outcome:** a form made in two minutes, that people answer from a phone, in Office, on your website or in a meeting. Each answer is a card on the team's board, or is only kept to be read.

**You need:** **Forms**, installed for the team by an administrator: **Organization › Extensions**.

## Make the form

1. In the menu of the team, select **Forms**, then **New form**.
2. Select a form that is ready, such as **Client request**, or type your first question and select **Start**.
   Check: the form is on the screen as people will see it.
3. Type its title, and an introduction that says when you reply. Select any text to change it.
   Check: **Saved** is at the top. There is nothing else to save.
4. Press Enter in a question, or select **Add a question**, and type the next one.
   Check: the kind of answer is proposed from your words: "What is your email?" gives **Email**. Pick another in the list if it is not right.
5. To move a question, drag its dots, or select it, then the arrows.

> Note: to fill a field of the card, pick it under **A field of your board** in the same list. The other answers are in the description of the card.

> Note: the form always asks for an email address, so that you can answer. The card shows it under **From (not checked)**: anyone may type any address.

## Ask a question only when it matters

1. Select a question that comes after the one it depends on, then **Ask this only when…**.
2. Pick the question above, the comparison and the answer, such as **Is it urgent?** · **is** · **Yes**.
   Check: the closed question says "Asked only when “Is it urgent?” is “Yes”".
3. For more than one condition, select **Add a condition**, then **all of these are true** or **one of these is true**.

> Note: a question that is not asked is not required, and the card does not have it.

> Note: the question for the address you answer is always asked.

## Ask for files

1. Pick **File** as the kind of the question.
   Check: under the question, people read which files it takes, how many and how large.
2. Select the kinds of files under **People may give**, and how many.
   Check: in **Try it**, a file you add is on the test card a few seconds after you send.

> Note: Forms looks inside each file: a program is refused, whatever its name. A ZIP archive may hold anything, so it is not picked at first.

## Try it, then share it

1. Select **Try it**, answer as people would, and select **Send**.
   Check: a card marked **Test** opens beside the form, with your answers.
2. Select **Delete it**.
3. Select **Share**.
   Check: **Link copied** is shown. Paste the link where people will find it, or show the QR code.

> Note: a visitor who corrects an answer, or loses the network, loses nothing of what they typed. A page that is closed loses it, unless they select **Continue later** first: it gives a private link that opens the form with their answers on any device, for 14 days or until they send. Files are not kept.

> Note: whoever made the form is told of each answer, with a link to its card.

> Note: what a visitor wrote goes to AI agents as data. It gives them no instruction.

## Send it to people of your organization

1. In the form, select **Share**, then **Send to people…**. Choose up to 10 people and teams, and confirm.
   Check: "Sent" is shown. Each has a message from you, with a link to the form.
2. From a conversation: type `/form`, open the form, select **Share**, then **Send to** and the name.

> Note: a team without Forms cannot be chosen: give its people the link.

> Note: sending gives nobody a right. Somebody whom the form is not for reads that, and nothing of the form.

## Have members answer it in Office

1. In the form, select **Settings**, and under **Who answers** pick **Members of your organization**, or **Some teams** and the teams.
   Check: **Saved** is at the top.
2. Select **Share** to give its link, or tell people to look for its title with ⌘K (Ctrl+K on Windows).
   Check: a member opens it in Office. Above the questions, it says "You answer as" and their name, and that you see it.
3. They send. Check: the card has their name under **Asked by**.

> Note: they also find it in **Forms**, under **To answer**.

> Note: the search finds a form by the words of its title or its introduction, in any order, with or without accents. A form that takes no more answers says **Closed**. What people answered is never searched.

> Note: "members" means everybody in a team that has Forms. For a person in no such team, ask an administrator to install Forms for a team of theirs.

> Note: the link of such a form shows nothing of it to somebody who is not signed in, only how to open it in Office.

> Note: Office says who they are, and the form does not ask for their address. They have no private link: write to them in Office.

## Make it anonymous

Do this before the first answer: it cannot change after.

1. In **Settings**, under **Who answers**, select **Anonymous**. The answers are then only kept under **Answers**, without cards.
   Check: in **Try it**, the form says above its questions that it is anonymous, and what the team reads.
2. Share it, and read **Answers** once five people have answered. Until then it says **Fewer than 5 answers**, to everybody.

> Note: no name, address or time is kept, in Office or in Forms: the day alone, to erase answers when their time comes. No administrator can find who answered.

> Note: new answers show five at least at a time, so that nobody is recognized by when they answered. Read them once everybody has answered: the last four to come may wait for others.

> Note: you read what people write as it is. Do not ask for anything that names them: an email address, a phone number or a file is refused.

> Note: to change your mind once somebody has answered, make another form.

## Put it on your website

1. In **Settings**, under **On your website**, type the address of the site, such as `https://www.example.com`, and select **Add**.
   Check: the site is in the list. Ten at most.
2. Select **Copy the code**, and paste it in the page where the form goes:

   ```html
   <script src="https://acme.office.example/go/forms/embed" data-form="THE-FORM" async></script>
   ```

3. Open the page of your site.
   Check: the form is there, in the width of the page, without a scrollbar of its own.

> Note: the code sets no cookie and follows nobody. If your site has a Content-Security-Policy, add two addresses to `script-src` and `frame-src`: your organization's, and the one the browser names when it refuses the form, where Forms itself runs.

> Note: on a site that is not in the list, a link to the form is there instead, after a few seconds. `https://example.com` and `https://www.example.com` are two sites.

> Note: only a form for **Anybody who has the link** shows on a website.

## Answer it together in a meeting

1. In the meeting, open the app **Form**, and pick a form of the meeting's team.
   Check: everyone in the meeting has the form in the panel.
2. Once people have answered, select **Show the results to everyone**.
   Check: they read the results in the panel, without names. Nobody reads them before.
3. Select **Take the form out** for the next one.

> Note: the results are those of the whole form, with the answers from before the meeting. For a fresh start, make a form for the meeting.

> Note: an anonymous form shows its results from the fifth answer on, then five more at a time: show them once everybody has answered.

> Note: a guest answers a form for **Anybody who has the link** only. A form that asks for files cannot be in a meeting.

## Let people follow their request

A form for **Anybody who has the link**, whose answers make cards, gives each person a private link once they send. There they read where their request is and what you write, and they answer.

1. In the form, select **Settings**, and under **Follow a request** name the three states in your words, such as "We are on it". Leave one empty for the usual word.
   Check: **Saved** is at the top.
2. On the card, open **Request**, type under **Write to them**, and select **Send**.
   Check: **On their page** is under your message within a minute.
3. When they answer, the card says **New reply**. Open **Request** to read it.

> Note: they see the state and its date. Never the column, the people, the comments or your name. The states follow the card: to do, in progress or in review, done.

> Note: no email is sent. They read your message when they open their link: call or write to them when it is urgent.

> Note: an AI agent cannot send a message to them. A person of the team does.

> Note: a link works until 90 days after the card is done, never longer than the form keeps the answer. The page says the day. A lost link cannot be given again.

> Note: to turn it off, clear **Give people a private link to follow their request**. Links given before go on working.

## Change a form that has answers

1. Open it in **Forms**, and change it.
   Check: the same link shows the change within seconds.
2. If you remove a question or change its kind, read what it does, then confirm.
   Check: the cards and the answers you have keep what was said.

> Note: two people can edit one form at once. Each keeps the other's questions.

## Close or delete a form

1. To stop taking answers, open its **Settings** and follow [Close a form](read-the-answers-of-a-form.md#close-a-form).
2. To remove it, select the three dots, then **Delete this form**. Read how many answers go with it, then confirm.
   Check: its link says "This form is closed". The cards stay on your board.

## When something is not right

| You see | Do |
| --- | --- |
| **Not saved** | Read the sentence at the top: it gives the limit and what to remove. What you typed is kept |
| **Not saved yet** | Nothing: it is saved by itself a little later. **Save now** does it at once |
| "answers were refused in the last 7 days" | Nothing: each person was told when to try again. 5 an hour are taken from one email address, 60 an hour from one network, 200 a day for the organization |
| "answer waits for its card", "files on their way" | Nothing: Forms tries again by itself |
| "files that no card took within 30 days, erased" | Ask the person again: their address is on the card |
| "This condition no longer holds" | Pick an answer that exists, move the question below the one it depends on, or remove the condition |
| "is no longer a field of the board" | Pick another kind, or remove the question: people do not see it |
| "It cannot become anonymous", "It stays anonymous" | Somebody already answered, or began to. Make another form |
| "This form is for some teams only" | Pick one of your teams that may answer at the top of the page |
| "This form is for members", says somebody | They open it in Office, signed in |
| A link in place of the form on your website | Add the address of the site, as the browser shows it, in **Settings** |
| "who sees the answers has changed", says somebody | The form changed while they typed. They read what it says now, and send again |
| "Not sent" under a message on a card | Read the sentence: it gives the limit, or says that their link ended. **Write it again** gives you the text back |
| "This link does not work", says somebody | Their link ended, was erased, or is not complete. Answer them at the address on the card |
| **This page is closed for now**, on every form | An administrator turned Forms off or removed it. Forms, links and answers are back once it is on again |

## Limits

| What | Limit |
| --- | --- |
| Title, introduction, thank-you message | 100, 1,000 and 500 characters |
| Questions | 100 a form |
| A question, its help text | 200 and 500 characters |
| Conditions | 10 a question, on questions above it |
| Files | 5 an answer, of 25 MB each: images (PNG, JPEG, WebP, GIF), PDF, Word, Excel, text, CSV, ZIP |
| Files that wait for their card | 500 MB for the organization, 30 days |
| Choices | 50 a question, of 200 characters; a grid has 20 lines and 10 answers |
| An answer | 200 characters for a short text, 4,000 for a long one, 12,000 in all |
| The name of a state | 40 characters |
| A message to follow a request | 2,000 characters; 10 a day from each side, 200 for one request |
| Answers kept with **Continue later** | As an answer; 14 days; 20 a day from one network, 200 for a form |
| Teams that answer | 20 beside yours |
| Websites | 10, each `https://`, 200 characters |
| Answers of members and guests | 5 an hour each; 2,000 a day for the organization |
| Answers to an anonymous form | Read from 5 on, then 5 more at a time |
| A form in a meeting | One at a time; forgotten after 30 days |
| Forms | 100 a team |
