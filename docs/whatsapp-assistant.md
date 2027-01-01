# Using FamilyFund through WhatsApp

Choose **Settings → Profile → WhatsApp Assistant**. Verify your email and WhatsApp number, then connect using the one-time message shown in your profile. An existing connection stays linked. Send `FAMILIES` to see the available families and `SWITCH` followed by the family slug to change the chat. The family selected in your browser stays the same.

## Ask in your own words

You can type or say one question at a time. You don’t need to memorize a command. For example, try “Am I up to date?”, “Which months haven’t I paid for?”, “When did I last pay?” or “Did my online payment go through?” To check a submission, ask “Has anyone reviewed my proof yet?”

You can ask for ideas or help finding the right words. Try “How can we make talking about dues less awkward?” or “Write a gentle reminder for our family group.” Follow up with “Make it shorter in Pidgin.” You’ll get wording you can copy and share yourself. Asking for a draft doesn’t send a reminder to anyone.

If a question like “How’s our family doing?” could mean different things, the assistant can ask what you have in mind. It can help you think through family relationships based on what you tell it. It can’t read relatives’ chats or tell how they feel from their payments.

Officers with report access can ask “How many of us chipped in this month?” for a comparison with the previous month. This counts people with positive scheduled dues, including those who paid in part. It shows how many paid in full and the amount received for each month. It excludes estimated dues and reversed payments. Your report permissions determine the branches shown.

Officers with the right permissions can also ask “How much is in our fund?”, “How much did we collect in March?” or “Who still needs to pay?” If a question could refer to either a personal balance or the family fund, say which one you mean. Each answer uses the records you can access for the linked family.

Shortcuts such as `BALANCE` and `DUES` still work. Send `HELP` for examples and the shortcuts available to you. Changes to records still require you to review the details and type the confirmation shown in WhatsApp.

## Ask by voice

After you connect, hold the microphone in the FamilyFund chat and ask one question. Try “What do I owe?” or “What was my last payment?” Record a fresh WhatsApp voice note, up to 60 seconds and 2 MB. Forwarded recordings and audio files are unsupported.

FamilyFund answers in private text by default. For five minutes after checking a balance, unpaid months, payments, a summary or a report, you can follow up by voice or text with “What about last month?” The assistant checks that period in the same family using your current permissions. After a family switch, ask the full question again.

For audio as well, open **Settings → Profile → WhatsApp Assistant**. Check the family name and choose **Enable spoken replies**. Each family has its own preference. Voice questions about your own records or permitted family totals can receive a short, AI-generated voice note after the text. Listen privately because it can include amounts. Each audio reply uses one additional WhatsApp message. Choose **Disable spoken replies** to return to text only.

If you can view reports and members, try asking “Who still owes for December?” The voice reply gives the month and the number of people with an outstanding balance, including anyone who paid in part. Names, individual balances and the link to the full list stay in private text. Your branch permissions apply to both replies.

Typed messages, individual member lookups, previews and confirmations stay in text. A voice note can start a draft within your existing permissions. Check every detail, especially the amount, name and payment method. Type the exact confirmation from the preview. Use text for account changes, approvals, rejections, posting expenses, cancellations and contacting an officer.

## Continue a conversation

You can ask a follow-up by text or voice for five minutes after an answer. Each reply uses current records and permissions for the linked family. A month without a year continues the year you were discussing. “This month” and “last month” always refer to today.

| Start with | Follow up with |
| --- | --- |
| “When did I last pay?” | “Show me the second receipt.” If you ask for “the receipt” and several payments are listed, reply with the position in the list. |
| “Do I owe anything for March?” | “What about February?” and then “What did I pay then?” |
| “What did we collect in March 2026?” | “Who still owes?” to check March, if you can view members. |
| `MEMBER Ada 2026-03` | If the name matches more than one member, reply with the full name. Ask “And February?” to check that person in another month. |
| `UNPAID 2026` | Reply with a month, such as “March”, to see the unpaid list for that month. |

After switching families or when the context expires, start with a full question. Send `HELP` for your available commands.

## Invite family members

If you can invite people across the family, open **Settings → Profile → WhatsApp Assistant** and choose **Enable transactions** for that family.

1. Type “Can you invite my sister?” and reply with her number or email. You can also type “Please invite ada@example.com and ben@example.com” or share up to 20 contacts together in the linked WhatsApp chat. Each card needs one number or email. For a card with several details, type the one you want instead. You can also send a list such as `INVITE 08031234567, ada@example.com`. Separate destinations with commas or line breaks.
2. Check the family and every destination in the preview. When you share multiple contact cards, the private preview shows each available name with its number or email. Long names may be shortened to keep the full destinations visible. The names are not sent to invitees. FamilyFund suggests a country for local numbers using the family currency or, when no country is clear from the currency, your verified WhatsApp number. For a relative abroad, use their full number including `+` and the country code. If a number looks wrong, send `CANCEL` and submit a corrected list.
3. Everyone defaults to **Member**. Officers who manage roles can add `as admin` or `as financial secretary` at the end of a typed invitation. That role applies to the entire list. Send separate lists for different roles.
4. Type the exact `CONFIRM TX-…` shown within ten minutes, or send `CANCEL`. A shared card or voice note cannot confirm an invitation. Each recipient gets a separate private invitation.

In the app, open **Family Invitations → Send invitation** or **AI Assistant → Invite members**. Select contacts using the phone picker where supported, choose one or more .vcf files, or enter the details manually. Choose one destination per person and adjust the country for any local number as needed. When reviewing several contacts, check the name beside each number or email. Entries without a shared name use a numbered label. Replacing a destination manually clears its saved name. Review the complete list, shared role and optional contribution tier before sending. Contact names, files and unselected details stay on the device. Information sent in a regular AI conversation is part of that chat.

Check **Family Invitations** for individual results. A queued invitation is waiting to be sent. **Awaiting acceptance** means the provider accepted the request. If delivery is unconfirmed, check with the recipient before cancelling and trying again. Pending invitations count toward the member limit. Links expire after seven days.

## Pay online

Send `PAY` to see your contribution balance and open **Self-Pay**. If several months are open, choose which ones to pay. For one month, send `PAY March 2026` or `PAY 2026-03`. You can pay up to six months in advance. `BALANCE` and `DUES` also include a link when you have eligible contributions.

Send `CAMPAIGNS` to see open installments in active campaigns. Personal balances and shared household balances are shown separately. Each item shows its due date and remaining amount after payments and waivers. Send `CAMPAIGNS 2` for the next five items, or `CAMPAIGN #42` with the item number shown to see the breakdown. After a list you can also say “Pay the second one” for up to five minutes.

Payment links are available when your family has online payments set up. Sign in with your own account, check the family, item, amount and fees, then choose **Pay** to continue to Paystack. An old link can become unavailable after a payment or membership change. Ask again for current balances. Opening a link never starts checkout. Keep card details, PINs and verification codes out of chat.

These lookups work without enabling officer transactions. Officers can use `PAY` for their own dues. `PAYMENT` followed by an amount and a member name is a separate command for recording a payment.

## Check an online payment

Send `STATUS` for up to five recent online contributions, campaign payments and autopay attempts in the linked family. Ask “Did my payment go through?” for the latest attempt. To check one payment, send `STATUS #42` with the **payment number** shown. You can also ask “Show me the second receipt” within five minutes of the list.

**Recorded** means FamilyFund found a matching payment and receipt. Sign in to open it. **Pending** and **Verified** mean a receipt is still outstanding. **Needs review** means FamilyFund couldn’t match the payment to a posted receipt. **Failed**, **Abandoned** and **Reversed** describe attempts that do not currently count toward your balance. If you were debited and see no receipt, ask a family officer before paying again.

The assistant checks FamilyFund’s records. A status request never starts a checkout or charges you. Keep bank references and card details out of chat. Use `PAYMENTS` for posted history, including transfers recorded by officers.

## Send a contribution receipt

Attach your own JPG, PNG or PDF (up to 10 MB) with a caption such as `PROOF 4000`. You can also send “I just transferred ₦4,000” and attach the file when prompted. Check the amount, date, payment method and family. Once you confirm, FamilyFund shares the receipt with reviewing officers. Your balance changes only after approval. You can follow its status in **Payment Proofs**.

For a transfer photo, you can have FamilyFund fill in the details.

1. Caption your own JPG or PNG with `SCAN`. Send the exact `READ SC-…` text within ten minutes to allow FamilyFund to read this photo on its server. It sends no receipt image to an external AI provider.
2. Check the family, amount and date against the original. This preview cannot verify that funds arrived. Type `CANCEL` if anything is wrong. For PDFs, unclear images or unsupported layouts, reattach the file with a caption like `PROOF 4000 2026-03-28`.
3. Type the separate `CONFIRM TX-…` text within ten minutes to submit for officer review. A voice note cannot authorize either step.

The reader accepts one completed bank transfer with a clear amount, a matching currency and a date such as “28 March 2026” or “2026-03-28”. It supports positive whole amounts, English labels, and images up to 8 megapixels and 6,000 pixels per side.

## Submit a campaign transfer

1. Send `CAMPAIGNS` and find the **item number** for your personal or shared household installment.
2. Attach your transfer receipt with the caption `PROOF CAMPAIGN #42 4000`, replacing 42 with your item number and 4000 with the amount you transferred. Add a date if needed, as in `PROOF CAMPAIGN #42 4000 2026-03-28`. You can also send the command first and attach the file when prompted.
3. For a JPG or PNG, you can use `SCAN CAMPAIGN #42` instead. The same separate permission to read a photo applies.
4. Check the family, campaign, installment, remaining balance, amount and date. Type the exact confirmation within ten minutes to share the receipt with reviewing officers. Send `CANCEL` to discard it. If the installment changes, request a fresh preview.

Until an officer approves the proof in **Payment Proofs**, your balance stays the same. Send `CAMPAIGN PROOFS` to track your own campaign submissions. A **proof number** refers to one submission and is separate from the campaign item number.

## Check a payment proof

Send `PROOFS` for your five latest contribution and campaign submissions in the selected family. Send `PROOF #42` with your own proof number to see its current status and any safe rejection note. Keep the # sign. Without it, `PROOF 42` starts a new draft for an amount of 42. You can also ask “Was my proof approved?” or “Why was my proof rejected?” For sensitive review notes, open **Payment Proofs** after signing in. These lookups never submit, approve or cancel a draft.

## Enable officer actions

1. In your signed-in profile, check the family named in **WhatsApp Assistant**. Choose **Enable transactions** on a private device. Each family requires separate consent. This control appears only for eligible roles.
2. Ask for one action at a time in your own words. For example, “Please log 4000 in cash from Ada Okafor yesterday.” Include the member’s name and one whole amount. If you omit a date or method, check the defaults of today (UTC) and bank transfer. Send `TRANSACTIONS` for optional shortcuts.
3. Read the preview, then reply with the exact `CONFIRM TX-…` message shown within ten minutes. Only the latest draft can be confirmed. Send `CANCEL` to discard it. A new draft, family switch, disabling transactions or disconnecting clears the previous confirmation.

| Example | What to check before confirming |
| --- | --- |
| `REMIND 2026-03` | Check every eligible recipient and balance for March. Use `REMIND Ada Okafor 2026-03` to preview one member. |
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

FamilyFund records transactions without moving money. A member cannot review their own proof or decide their own expense request in WhatsApp. Expense approvals depend on the family’s plan and settings. Officers with access limited to particular branches cannot use family-wide expense requests in chat. Officers review campaign proofs on the website.

If a reply is delayed, check the ledger before creating a new draft. A repeated confirmation cannot record the same draft twice. **Disable transactions** in your profile to turn off officer actions for that family. **Disconnect assistant**, `UNLINK` or changing your WhatsApp number removes access for all linked families. Previously recorded transactions remain in the ledger.

## Record expenses and review requests in your own words

- “We spent 1500 on transport yesterday. Please log it.” The preview shows the amount, date and purpose. If your family requires independent approval, confirming submits a request and leaves the balance unchanged.
- “Which expense requests are waiting for review?” or “Show me the pending payment proofs.” For both lists, ask “What’s waiting for my review?”
- “Show me expense request #7.” Inspecting an item never approves it. For an independent decision, type “Please approve expense request #7” or “Decline expense request #7 because the invoice is missing.” Only after the approved expense is paid, ask “Mark expense request #7 as paid” and confirm separately.
- “Can I see payment proof #42?” Sign in using the receipt link and check the payment against your records. Type “Please approve proof #42” to preview the allocation, or “Decline proof #42 because the amount doesn’t match.” Confirming an approval records the payment. A rejection records your reason, which the member may see.

Use the number from your own queue. After viewing one item, you can type “Approve it” within five minutes. After a list or another question, give the type and number again. You can dictate a new expense, but decisions and confirmations must be typed. Each change still needs its own confirmation.

## Prepare WhatsApp reminders

With **Enable transactions** on, officers who can view reports and members and record payments or expenses can prepare reminders if the family plan includes WhatsApp reminders.

1. Try “Give Ada Okafor a nudge about her dues for March 2026” or “Please follow up with everyone who still owes this month.” Choose the current month or an earlier one. You can also ask “Who still owes for March 2026?” and follow up with “Please remind them.” If the assistant needs a name or a month, it will ask before showing a preview.
2. Review the family, month, full list of recipients, and the balance each would see. The unpaid report shows only that month’s balance. The WhatsApp template includes earlier unpaid contributions too. On or after the due date in UTC, recipients get a follow-up instead of an initial reminder.
3. Type the exact confirmation within ten minutes, or send `CANCEL`. A voice note can prepare the preview. Only typed confirmation queues messages. If the list or amounts change, ask for another preview.
4. Check **Contributions → the member’s contribution → Reminder Delivery Log** for delivery updates. Queued messages still have to pass a final eligibility check. WhatsApp acceptance and delivery are separate steps.

Each preview covers up to 20 recipients. Larger groups need individual previews. The assistant skips paid or unscheduled contributions, archived members, shared or unverified WhatsApp numbers, disabled channels or reminder types, and contributions with pending WhatsApp reminders or attempts in the past 24 hours. The automatic schedule respects the same WhatsApp delivery history and still sends other enabled channels. A branch officer must be able to view all balances included in a message. The family needs enough WhatsApp allowance for the preview, confirmation reply and recipients.

## Privacy

Typed shortcuts such as `BALANCE` and `INVITE ada@example.com` and shared contact cards skip AI. For conversational invitations, FamilyFund replaces detected phone numbers and email addresses with placeholders before interpretation. Other text, including names and amounts you type, may reach the AI provider. Type invitation details or share a contact card. The AI provider transcribes voice notes and can write conversational replies, interpret your question or suggest a draft. FamilyFund checks permissions and calculates amounts. For up to five minutes, the AI provider can receive a topic label and period to understand a follow-up. Ask again with any details you want to keep when rewriting a draft. It receives no earlier messages, receipt files or ledger query results. Voice notes use your family’s AI allowance. FamilyFund generates spoken summaries on its own server and sends the audio through WhatsApp.

FamilyFund keeps private assistant messages out of the shared family inbox. For follow-ups, it keeps encrypted references to the topic, period, membership, selected member, campaign installment, online payment, expense request, proof or receipt numbers and message time for up to five minutes. Each queued reminder carries a separate encrypted authorization for its recipient. Delivery history and the officer’s batch audit remain available. It does not save a transcript or recording to the ledger. Submitted proofs, approved records, audit entries and ordinary payment notifications follow the same visibility rules as in FamilyFund. Never share passwords, one-time login codes or card details in chat.
