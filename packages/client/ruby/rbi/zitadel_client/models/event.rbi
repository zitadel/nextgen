# typed: true

module ZitadelClient::Models
  module Event
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ApplicationClientSecretRotatedEvent)) }
    def self.as_application_client_secret_rotated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.application_client_secret_rotated_event_variant?(arg0); end

    sig { params(arg0: ApplicationClientSecretRotatedEvent).returns(ApplicationClientSecretRotatedEvent) }
    def self.from_application_client_secret_rotated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ApplicationCreatedEvent)) }
    def self.as_application_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.application_created_event_variant?(arg0); end

    sig { params(arg0: ApplicationCreatedEvent).returns(ApplicationCreatedEvent) }
    def self.from_application_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ApplicationUpdatedEvent)) }
    def self.as_application_updated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.application_updated_event_variant?(arg0); end

    sig { params(arg0: ApplicationUpdatedEvent).returns(ApplicationUpdatedEvent) }
    def self.from_application_updated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthAttemptCreatedEvent)) }
    def self.as_auth_attempt_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_attempt_created_event_variant?(arg0); end

    sig { params(arg0: AuthAttemptCreatedEvent).returns(AuthAttemptCreatedEvent) }
    def self.from_auth_attempt_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthAttemptHandedOffEvent)) }
    def self.as_auth_attempt_handed_off_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_attempt_handed_off_event_variant?(arg0); end

    sig { params(arg0: AuthAttemptHandedOffEvent).returns(AuthAttemptHandedOffEvent) }
    def self.from_auth_attempt_handed_off_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthCheckFailedEvent)) }
    def self.as_auth_check_failed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_check_failed_event_variant?(arg0); end

    sig { params(arg0: AuthCheckFailedEvent).returns(AuthCheckFailedEvent) }
    def self.from_auth_check_failed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthCheckSucceededEvent)) }
    def self.as_auth_check_succeeded_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_check_succeeded_event_variant?(arg0); end

    sig { params(arg0: AuthCheckSucceededEvent).returns(AuthCheckSucceededEvent) }
    def self.from_auth_check_succeeded_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthConsentGrantedEvent)) }
    def self.as_auth_consent_granted_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_consent_granted_event_variant?(arg0); end

    sig { params(arg0: AuthConsentGrantedEvent).returns(AuthConsentGrantedEvent) }
    def self.from_auth_consent_granted_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthFactorPasskeyEnrolledEvent)) }
    def self.as_auth_factor_passkey_enrolled_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_factor_passkey_enrolled_event_variant?(arg0); end

    sig { params(arg0: AuthFactorPasskeyEnrolledEvent).returns(AuthFactorPasskeyEnrolledEvent) }
    def self.from_auth_factor_passkey_enrolled_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthFactorPasskeyEnrollmentRefusedEvent)) }
    def self.as_auth_factor_passkey_enrollment_refused_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_factor_passkey_enrollment_refused_event_variant?(arg0); end

    sig { params(arg0: AuthFactorPasskeyEnrollmentRefusedEvent).returns(AuthFactorPasskeyEnrollmentRefusedEvent) }
    def self.from_auth_factor_passkey_enrollment_refused_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthFactorPasskeyRemovedEvent)) }
    def self.as_auth_factor_passkey_removed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_factor_passkey_removed_event_variant?(arg0); end

    sig { params(arg0: AuthFactorPasskeyRemovedEvent).returns(AuthFactorPasskeyRemovedEvent) }
    def self.from_auth_factor_passkey_removed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthFactorPasskeyRenamedEvent)) }
    def self.as_auth_factor_passkey_renamed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_factor_passkey_renamed_event_variant?(arg0); end

    sig { params(arg0: AuthFactorPasskeyRenamedEvent).returns(AuthFactorPasskeyRenamedEvent) }
    def self.from_auth_factor_passkey_renamed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthFactorPasswordSetEvent)) }
    def self.as_auth_factor_password_set_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_factor_password_set_event_variant?(arg0); end

    sig { params(arg0: AuthFactorPasswordSetEvent).returns(AuthFactorPasswordSetEvent) }
    def self.from_auth_factor_password_set_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthRequestCreatedEvent)) }
    def self.as_auth_request_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_request_created_event_variant?(arg0); end

    sig { params(arg0: AuthRequestCreatedEvent).returns(AuthRequestCreatedEvent) }
    def self.from_auth_request_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthRequestExchangeFailedEvent)) }
    def self.as_auth_request_exchange_failed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_request_exchange_failed_event_variant?(arg0); end

    sig { params(arg0: AuthRequestExchangeFailedEvent).returns(AuthRequestExchangeFailedEvent) }
    def self.from_auth_request_exchange_failed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthRequestRefusedEvent)) }
    def self.as_auth_request_refused_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_request_refused_event_variant?(arg0); end

    sig { params(arg0: AuthRequestRefusedEvent).returns(AuthRequestRefusedEvent) }
    def self.from_auth_request_refused_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthSsoAuthorizationFailedEvent)) }
    def self.as_auth_sso_authorization_failed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_sso_authorization_failed_event_variant?(arg0); end

    sig { params(arg0: AuthSsoAuthorizationFailedEvent).returns(AuthSsoAuthorizationFailedEvent) }
    def self.from_auth_sso_authorization_failed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthSsoExchangeFailedEvent)) }
    def self.as_auth_sso_exchange_failed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_sso_exchange_failed_event_variant?(arg0); end

    sig { params(arg0: AuthSsoExchangeFailedEvent).returns(AuthSsoExchangeFailedEvent) }
    def self.from_auth_sso_exchange_failed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthSsoExchangeSucceededEvent)) }
    def self.as_auth_sso_exchange_succeeded_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_sso_exchange_succeeded_event_variant?(arg0); end

    sig { params(arg0: AuthSsoExchangeSucceededEvent).returns(AuthSsoExchangeSucceededEvent) }
    def self.from_auth_sso_exchange_succeeded_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthTokenIssuedEvent)) }
    def self.as_auth_token_issued_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_token_issued_event_variant?(arg0); end

    sig { params(arg0: AuthTokenIssuedEvent).returns(AuthTokenIssuedEvent) }
    def self.from_auth_token_issued_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthTokenRevokedEvent)) }
    def self.as_auth_token_revoked_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.auth_token_revoked_event_variant?(arg0); end

    sig { params(arg0: AuthTokenRevokedEvent).returns(AuthTokenRevokedEvent) }
    def self.from_auth_token_revoked_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthzDelegationCreatedEvent)) }
    def self.as_authz_delegation_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.authz_delegation_created_event_variant?(arg0); end

    sig { params(arg0: AuthzDelegationCreatedEvent).returns(AuthzDelegationCreatedEvent) }
    def self.from_authz_delegation_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(AuthzDelegationRevokedEvent)) }
    def self.as_authz_delegation_revoked_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.authz_delegation_revoked_event_variant?(arg0); end

    sig { params(arg0: AuthzDelegationRevokedEvent).returns(AuthzDelegationRevokedEvent) }
    def self.from_authz_delegation_revoked_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(BrandingCreatedEvent)) }
    def self.as_branding_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.branding_created_event_variant?(arg0); end

    sig { params(arg0: BrandingCreatedEvent).returns(BrandingCreatedEvent) }
    def self.from_branding_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ClaimChallengeCreatedEvent)) }
    def self.as_claim_challenge_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.claim_challenge_created_event_variant?(arg0); end

    sig { params(arg0: ClaimChallengeCreatedEvent).returns(ClaimChallengeCreatedEvent) }
    def self.from_claim_challenge_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ClaimCompletedEvent)) }
    def self.as_claim_completed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.claim_completed_event_variant?(arg0); end

    sig { params(arg0: ClaimCompletedEvent).returns(ClaimCompletedEvent) }
    def self.from_claim_completed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ConnectionCreatedEvent)) }
    def self.as_connection_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.connection_created_event_variant?(arg0); end

    sig { params(arg0: ConnectionCreatedEvent).returns(ConnectionCreatedEvent) }
    def self.from_connection_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ConnectionIdentityLinkCreatedEvent)) }
    def self.as_connection_identity_link_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.connection_identity_link_created_event_variant?(arg0); end

    sig { params(arg0: ConnectionIdentityLinkCreatedEvent).returns(ConnectionIdentityLinkCreatedEvent) }
    def self.from_connection_identity_link_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ConnectionIdentityLinkDeletedEvent)) }
    def self.as_connection_identity_link_deleted_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.connection_identity_link_deleted_event_variant?(arg0); end

    sig { params(arg0: ConnectionIdentityLinkDeletedEvent).returns(ConnectionIdentityLinkDeletedEvent) }
    def self.from_connection_identity_link_deleted_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ConnectionUpdatedEvent)) }
    def self.as_connection_updated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.connection_updated_event_variant?(arg0); end

    sig { params(arg0: ConnectionUpdatedEvent).returns(ConnectionUpdatedEvent) }
    def self.from_connection_updated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(DeploymentCreatedEvent)) }
    def self.as_deployment_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.deployment_created_event_variant?(arg0); end

    sig { params(arg0: DeploymentCreatedEvent).returns(DeploymentCreatedEvent) }
    def self.from_deployment_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowSignupChallengeConsumedEvent)) }
    def self.as_flow_signup_challenge_consumed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flow_signup_challenge_consumed_event_variant?(arg0); end

    sig { params(arg0: FlowSignupChallengeConsumedEvent).returns(FlowSignupChallengeConsumedEvent) }
    def self.from_flow_signup_challenge_consumed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowSignupChallengeIssuedEvent)) }
    def self.as_flow_signup_challenge_issued_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flow_signup_challenge_issued_event_variant?(arg0); end

    sig { params(arg0: FlowSignupChallengeIssuedEvent).returns(FlowSignupChallengeIssuedEvent) }
    def self.from_flow_signup_challenge_issued_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowdefCreatedEvent)) }
    def self.as_flowdef_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flowdef_created_event_variant?(arg0); end

    sig { params(arg0: FlowdefCreatedEvent).returns(FlowdefCreatedEvent) }
    def self.from_flowdef_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowdefDeletedEvent)) }
    def self.as_flowdef_deleted_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flowdef_deleted_event_variant?(arg0); end

    sig { params(arg0: FlowdefDeletedEvent).returns(FlowdefDeletedEvent) }
    def self.from_flowdef_deleted_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowdefUpdatedEvent)) }
    def self.as_flowdef_updated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flowdef_updated_event_variant?(arg0); end

    sig { params(arg0: FlowdefUpdatedEvent).returns(FlowdefUpdatedEvent) }
    def self.from_flowdef_updated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(InvitationAcceptedEvent)) }
    def self.as_invitation_accepted_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.invitation_accepted_event_variant?(arg0); end

    sig { params(arg0: InvitationAcceptedEvent).returns(InvitationAcceptedEvent) }
    def self.from_invitation_accepted_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(InvitationCancelledEvent)) }
    def self.as_invitation_cancelled_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.invitation_cancelled_event_variant?(arg0); end

    sig { params(arg0: InvitationCancelledEvent).returns(InvitationCancelledEvent) }
    def self.from_invitation_cancelled_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(InvitationCreatedEvent)) }
    def self.as_invitation_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.invitation_created_event_variant?(arg0); end

    sig { params(arg0: InvitationCreatedEvent).returns(InvitationCreatedEvent) }
    def self.from_invitation_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(InvitationRejectedEvent)) }
    def self.as_invitation_rejected_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.invitation_rejected_event_variant?(arg0); end

    sig { params(arg0: InvitationRejectedEvent).returns(InvitationRejectedEvent) }
    def self.from_invitation_rejected_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(OauthSettingsCreatedEvent)) }
    def self.as_oauth_settings_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.oauth_settings_created_event_variant?(arg0); end

    sig { params(arg0: OauthSettingsCreatedEvent).returns(OauthSettingsCreatedEvent) }
    def self.from_oauth_settings_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(OriginAddedEvent)) }
    def self.as_origin_added_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.origin_added_event_variant?(arg0); end

    sig { params(arg0: OriginAddedEvent).returns(OriginAddedEvent) }
    def self.from_origin_added_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(OriginRemovedEvent)) }
    def self.as_origin_removed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.origin_removed_event_variant?(arg0); end

    sig { params(arg0: OriginRemovedEvent).returns(OriginRemovedEvent) }
    def self.from_origin_removed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(PolicyCreatedEvent)) }
    def self.as_policy_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.policy_created_event_variant?(arg0); end

    sig { params(arg0: PolicyCreatedEvent).returns(PolicyCreatedEvent) }
    def self.from_policy_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(PolicyEvaluateAllowedEvent)) }
    def self.as_policy_evaluate_allowed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.policy_evaluate_allowed_event_variant?(arg0); end

    sig { params(arg0: PolicyEvaluateAllowedEvent).returns(PolicyEvaluateAllowedEvent) }
    def self.from_policy_evaluate_allowed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(PolicyEvaluateDeniedEvent)) }
    def self.as_policy_evaluate_denied_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.policy_evaluate_denied_event_variant?(arg0); end

    sig { params(arg0: PolicyEvaluateDeniedEvent).returns(PolicyEvaluateDeniedEvent) }
    def self.from_policy_evaluate_denied_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(PolicyUpdatedEvent)) }
    def self.as_policy_updated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.policy_updated_event_variant?(arg0); end

    sig { params(arg0: PolicyUpdatedEvent).returns(PolicyUpdatedEvent) }
    def self.from_policy_updated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(PreviewRemovedEvent)) }
    def self.as_preview_removed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.preview_removed_event_variant?(arg0); end

    sig { params(arg0: PreviewRemovedEvent).returns(PreviewRemovedEvent) }
    def self.from_preview_removed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ProjectCreatedEvent)) }
    def self.as_project_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.project_created_event_variant?(arg0); end

    sig { params(arg0: ProjectCreatedEvent).returns(ProjectCreatedEvent) }
    def self.from_project_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ProjectDeletedEvent)) }
    def self.as_project_deleted_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.project_deleted_event_variant?(arg0); end

    sig { params(arg0: ProjectDeletedEvent).returns(ProjectDeletedEvent) }
    def self.from_project_deleted_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ProjectUpdatedEvent)) }
    def self.as_project_updated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.project_updated_event_variant?(arg0); end

    sig { params(arg0: ProjectUpdatedEvent).returns(ProjectUpdatedEvent) }
    def self.from_project_updated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ReleaseCreatedEvent)) }
    def self.as_release_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.release_created_event_variant?(arg0); end

    sig { params(arg0: ReleaseCreatedEvent).returns(ReleaseCreatedEvent) }
    def self.from_release_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ReleaseRevokedEvent)) }
    def self.as_release_revoked_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.release_revoked_event_variant?(arg0); end

    sig { params(arg0: ReleaseRevokedEvent).returns(ReleaseRevokedEvent) }
    def self.from_release_revoked_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(RequestApiEvent)) }
    def self.as_request_api_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.request_api_event_variant?(arg0); end

    sig { params(arg0: RequestApiEvent).returns(RequestApiEvent) }
    def self.from_request_api_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(RoleAssignmentCreatedEvent)) }
    def self.as_role_assignment_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.role_assignment_created_event_variant?(arg0); end

    sig { params(arg0: RoleAssignmentCreatedEvent).returns(RoleAssignmentCreatedEvent) }
    def self.from_role_assignment_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(RoleAssignmentDeletedEvent)) }
    def self.as_role_assignment_deleted_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.role_assignment_deleted_event_variant?(arg0); end

    sig { params(arg0: RoleAssignmentDeletedEvent).returns(RoleAssignmentDeletedEvent) }
    def self.from_role_assignment_deleted_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SchemaCreatedEvent)) }
    def self.as_schema_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.schema_created_event_variant?(arg0); end

    sig { params(arg0: SchemaCreatedEvent).returns(SchemaCreatedEvent) }
    def self.from_schema_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SessionDeletedEvent)) }
    def self.as_session_deleted_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.session_deleted_event_variant?(arg0); end

    sig { params(arg0: SessionDeletedEvent).returns(SessionDeletedEvent) }
    def self.from_session_deleted_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SessionEstablishedEvent)) }
    def self.as_session_established_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.session_established_event_variant?(arg0); end

    sig { params(arg0: SessionEstablishedEvent).returns(SessionEstablishedEvent) }
    def self.from_session_established_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(SessionExpiredEvent)) }
    def self.as_session_expired_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.session_expired_event_variant?(arg0); end

    sig { params(arg0: SessionExpiredEvent).returns(SessionExpiredEvent) }
    def self.from_session_expired_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(TeamCreatedEvent)) }
    def self.as_team_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.team_created_event_variant?(arg0); end

    sig { params(arg0: TeamCreatedEvent).returns(TeamCreatedEvent) }
    def self.from_team_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(TeamDeactivatedEvent)) }
    def self.as_team_deactivated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.team_deactivated_event_variant?(arg0); end

    sig { params(arg0: TeamDeactivatedEvent).returns(TeamDeactivatedEvent) }
    def self.from_team_deactivated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(TeamMembershipUpdatedEvent)) }
    def self.as_team_membership_updated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.team_membership_updated_event_variant?(arg0); end

    sig { params(arg0: TeamMembershipUpdatedEvent).returns(TeamMembershipUpdatedEvent) }
    def self.from_team_membership_updated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(TeamUpdatedEvent)) }
    def self.as_team_updated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.team_updated_event_variant?(arg0); end

    sig { params(arg0: TeamUpdatedEvent).returns(TeamUpdatedEvent) }
    def self.from_team_updated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserCreateFailedEvent)) }
    def self.as_user_create_failed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_create_failed_event_variant?(arg0); end

    sig { params(arg0: UserCreateFailedEvent).returns(UserCreateFailedEvent) }
    def self.from_user_create_failed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserCreatedEvent)) }
    def self.as_user_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_created_event_variant?(arg0); end

    sig { params(arg0: UserCreatedEvent).returns(UserCreatedEvent) }
    def self.from_user_created_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserDeactivatedEvent)) }
    def self.as_user_deactivated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_deactivated_event_variant?(arg0); end

    sig { params(arg0: UserDeactivatedEvent).returns(UserDeactivatedEvent) }
    def self.from_user_deactivated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserDeletedEvent)) }
    def self.as_user_deleted_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_deleted_event_variant?(arg0); end

    sig { params(arg0: UserDeletedEvent).returns(UserDeletedEvent) }
    def self.from_user_deleted_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(UserUpdatedEvent)) }
    def self.as_user_updated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.user_updated_event_variant?(arg0); end

    sig { params(arg0: UserUpdatedEvent).returns(UserUpdatedEvent) }
    def self.from_user_updated_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(VariableRemovedEvent)) }
    def self.as_variable_removed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.variable_removed_event_variant?(arg0); end

    sig { params(arg0: VariableRemovedEvent).returns(VariableRemovedEvent) }
    def self.from_variable_removed_event(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(VariableSetEvent)) }
    def self.as_variable_set_event(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.variable_set_event_variant?(arg0); end

    sig { params(arg0: VariableSetEvent).returns(VariableSetEvent) }
    def self.from_variable_set_event(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
