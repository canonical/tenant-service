## ADDED Requirements

### Requirement: Ids in Permission Events
The system SHALL write the ids of a permission event in lower case. This applies to the subject, the object and the key of the event. It applies whatever the case of the ids in the request. The database compares ids whatever their case, and the consumers of the event compare them as text.

#### Scenario: A request with an id in upper case
- **WHEN** a request that publishes a permission event names a tenant or an account with an id in upper case
- **THEN** the event names the tenant and the account with their ids in lower case
- **AND** the key of the event is the id of the tenant in lower case
