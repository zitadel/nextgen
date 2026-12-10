---
"@zitadel/sdk-resource": minor
---

`decided(caller, action, context, run)` asks Zitadel whether the caller may take an action, as one of the API's clients. It runs `run` on allow and reports `succeeded`, or `failed` when `run` throws. It throws `ZitadelDenied` on deny and `ZitadelApprovalPending` with the approval page on ask; passing that error's `decisionId` resumes the decision once a person approved it.
