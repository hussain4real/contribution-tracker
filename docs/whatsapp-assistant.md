# Using FamilyFund through WhatsApp

Choose **Settings → Profile → WhatsApp Assistant**. Verify your email and WhatsApp number, then connect using the one-time message shown in your profile. An existing connection stays linked. Send `FAMILIES` to see the available families and `SWITCH` followed by the family slug to change the chat. The family selected in your browser stays the same.

## Ask by voice

After you connect, hold the microphone in the FamilyFund chat and ask one question. Try “What do I owe?” or “What was my last payment?” Record a fresh WhatsApp voice note, up to 60 seconds and 2 MB. Forwarded recordings and audio files are unsupported.

FamilyFund answers in private text by default. For five minutes after checking a balance, unpaid months, payments, a summary or a report, you can follow up by voice or text with “What about last month?” The assistant checks that period in the same family using your current permissions. After a family switch, ask the full question again.

For audio as well, open **Settings → Profile → WhatsApp Assistant**. Check the family name and choose **Enable spoken replies**. Each family has its own preference. Voice questions about your own records or permitted family totals can receive a short, AI-generated voice note after the text. Listen privately because it can include amounts. Each audio reply uses one additional WhatsApp message. Choose **Disable spoken replies** to return to text only.

Typed messages, individual member lookups, lists of people, previews and confirmations stay in text. A voice note can start a draft within your existing permissions. Check every detail, especially the amount, name and payment method. Type the exact confirmation from the preview. Use text for account changes, approvals, rejections, posting expenses, cancellations and contacting an officer.

## Send a contribution receipt

Attach your own JPG, PNG or PDF (up to 10 MB) with a caption such as `PROOF 4000`. You can also send “I just transferred ₦4,000” and attach the file when prompted. Check the amount, date, payment method and family. Once you confirm, FamilyFund shares the receipt with reviewing officers. Your balance changes only after approval. You can follow its status in **Payment Proofs**.

## Enable officer actions

1. In your signed-in profile, check the family named in **WhatsApp Assistant**. Choose **Enable transactions** on a private device. Each family requires separate consent. This control appears only for eligible roles.
2. Send `TRANSACTIONS` for the commands available to you. You can still use `HELP` for balance, receipt and report commands.
3. Read the preview, then reply with the exact `CONFIRM TX-…` message shown within ten minutes. Only the latest draft can be confirmed. Send `CANCEL` to discard it. A new draft, family switch, disabling transactions or disconnecting clears the previous confirmation.

| Example | What to check before confirming |
| --- | --- |
| `PAYMENT 4000 Ada Okafor` | Check the member, oldest unpaid contributions, any advance allocation and duplicate warning. Recording a payment queues the normal member receipt. |
| `PAYMENT 4000 2026-03-28 CASH Ada Okafor` | Check the historical date and cash payment method. |
| `EXPENSE 1500 Transport` | Check whether it records spending immediately or submits a request for independent approval. |
| `PENDING` | Lists up to five open contribution proofs and five open expense requests within your access. This lookup makes no changes. |
| `APPROVE PROOF 42` | Sign in to inspect the receipt. Approval records the contribution payment. |
| `REJECT PROOF 42 Wrong amount` | Check the reason. Rejection leaves the balance unchanged. |
| `APPROVE EXPENSE 7` | Check the request and how many independent approvals are needed. |
| `REJECT EXPENSE 7 Missing invoice` | Check the reason before rejecting the request. |
| `POST EXPENSE 7` | Use only once the approved expense has actually been paid. Posting reduces the recorded fund balance. |

Use whole amounts in your family’s currency, with an optional `YYYY-MM-DD` after the amount. Dates default to the day the message was sent in UTC. Proofs and payments default to bank transfer. Add `CASH` after the amount or date for cash.

FamilyFund records transactions without moving money. A member cannot review their own proof or decide their own expense request in WhatsApp. Expense approvals depend on the family’s plan and settings. Officers with access limited to particular branches cannot use family-wide expense requests in chat. For campaign proofs, use the website.

If a reply is delayed, check the ledger before creating a new draft. A repeated confirmation cannot record the same draft twice. **Disable transactions** in your profile to turn off officer actions for that family. **Disconnect assistant**, `UNLINK` or changing your WhatsApp number removes access for all linked families. Previously recorded transactions remain in the ledger.

## Privacy

Typed commands such as `BALANCE` skip AI. The AI provider transcribes voice notes and may interpret questions in your own words or suggest a draft. It receives no receipt files or ledger query results. Voice notes use your family’s AI allowance. FamilyFund generates spoken summaries on its own server and sends the audio through WhatsApp.

FamilyFund keeps private assistant messages out of the shared family inbox. It remembers the topic, membership and message time briefly for date follow-ups. It does not save a transcript or recording to the ledger. Submitted proofs, approved records, audit entries and ordinary payment notifications follow the same visibility rules as in FamilyFund. Never share passwords, one-time login codes or card details in chat.
