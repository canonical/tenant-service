## MODIFIED Requirements

### Requirement: Failures and refusals tell the caller what to do
For `InviteMember`, `UpdateTenant`, `ProvisionUser`, `RemoveTenantUser`, `CreateTenant`, `LookupTenants`, MFA policy, `TenantSignInService` and `TenantSSOPolicyService` RPCs, the system SHALL map rule refusals to their status code with `<REASON>: ` prefix and `google.rpc.ErrorInfo` (`tenant-service` domain), lock timeouts to `ABORTED`, statement timeouts to `UNAVAILABLE`, and other/Kratos/commit failures to `INTERNAL` with a fixed message, logging the error. Other RPCs report failures as before.

#### Scenario: A refusal with a reason
- **WHEN** `JoinTenant` refuses an address that is not admitted
- **THEN** the status is `FAILED_PRECONDITION`
- **AND** the message starts with `NOT_ADMITTED: `
- **AND** the status has an `ErrorInfo` detail with reason `NOT_ADMITTED` and domain `tenant-service`

#### Scenario: A policy write that cannot get the lock
- **WHEN** `SetTenantSSOPolicy` waits for the tenant's row longer than the lock timeout
- **THEN** the call fails with `ABORTED`
- **AND** the message says to try again

#### Scenario: A lookup that takes too long
- **WHEN** the statement timeout cancels a statement of `LookupTenants`
- **THEN** the lookup fails with `UNAVAILABLE`

#### Scenario: The commit fails
- **WHEN** the handler of a writing RPC succeeds and the system cannot commit its transaction
- **THEN** the status is `INTERNAL` with the message `transaction failed`
- **AND** the message does not contain the error text of the database

#### Scenario: An unexpected error
- **WHEN** a database error that is not a timeout reaches a handler
- **THEN** the status is `INTERNAL`
- **AND** the message contains no error text and no name of a table or host
