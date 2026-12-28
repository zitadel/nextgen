# typed: true

module ZitadelClient::Models
  module InlineObject56
    sig { returns(T::Array[Symbol]) }
    def self.openapi_one_of; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.serialize_oneof(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(EncKeyDecryptFailed)) }
    def self.as_enc_key_decrypt_failed(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.enc_key_decrypt_failed_variant?(arg0); end

    sig { params(arg0: EncKeyDecryptFailed).returns(EncKeyDecryptFailed) }
    def self.from_enc_key_decrypt_failed(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(EncKeyEncryptFailed)) }
    def self.as_enc_key_encrypt_failed(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.enc_key_encrypt_failed_variant?(arg0); end

    sig { params(arg0: EncKeyEncryptFailed).returns(EncKeyEncryptFailed) }
    def self.from_enc_key_encrypt_failed(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(EncKeyNotFound)) }
    def self.as_enc_key_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.enc_key_not_found_variant?(arg0); end

    sig { params(arg0: EncKeyNotFound).returns(EncKeyNotFound) }
    def self.from_enc_key_not_found(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(FlowIntegrity)) }
    def self.as_flow_integrity(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.flow_integrity_variant?(arg0); end

    sig { params(arg0: FlowIntegrity).returns(FlowIntegrity) }
    def self.from_flow_integrity(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ConnEndpointCleartext)) }
    def self.as_conn_endpoint_cleartext(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.conn_endpoint_cleartext_variant?(arg0); end

    sig { params(arg0: ConnEndpointCleartext).returns(ConnEndpointCleartext) }
    def self.from_conn_endpoint_cleartext(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ConnEndpointsPartial)) }
    def self.as_conn_endpoints_partial(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.conn_endpoints_partial_variant?(arg0); end

    sig { params(arg0: ConnEndpointsPartial).returns(ConnEndpointsPartial) }
    def self.from_conn_endpoints_partial(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ConnProtocolBlockMissing)) }
    def self.as_conn_protocol_block_missing(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.conn_protocol_block_missing_variant?(arg0); end

    sig { params(arg0: ConnProtocolBlockMissing).returns(ConnProtocolBlockMissing) }
    def self.from_conn_protocol_block_missing(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(ConnScopesMissingOpenid)) }
    def self.as_conn_scopes_missing_openid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.conn_scopes_missing_openid_variant?(arg0); end

    sig { params(arg0: ConnScopesMissingOpenid).returns(ConnScopesMissingOpenid) }
    def self.from_conn_scopes_missing_openid(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(Internal)) }
    def self.as_internal(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.internal_variant?(arg0); end

    sig { params(arg0: Internal).returns(Internal) }
    def self.from_internal(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(TknInvalid)) }
    def self.as_tkn_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.tkn_invalid_variant?(arg0); end

    sig { params(arg0: TknInvalid).returns(TknInvalid) }
    def self.from_tkn_invalid(arg0); end

    sig { params(arg0: T.untyped).returns(T.nilable(EncKeyUnknownAlg)) }
    def self.as_enc_key_unknown_alg(arg0); end

    sig { params(arg0: T.untyped).returns(T::Boolean) }
    def self.enc_key_unknown_alg_variant?(arg0); end

    sig { params(arg0: EncKeyUnknownAlg).returns(EncKeyUnknownAlg) }
    def self.from_enc_key_unknown_alg(arg0); end

    sig { returns(Symbol) }
    def self.openapi_discriminator_name; end

    sig { returns(T::Hash[String, Symbol]) }
    def self.openapi_discriminator_mapping; end

    sig { params(arg0: T.untyped).returns(T.untyped) }
    def self.build(arg0); end
  end
end
