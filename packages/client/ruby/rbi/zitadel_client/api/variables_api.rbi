# typed: true

module ZitadelClient
  module Api
    class VariablesApi < BaseApi
      sig do
        params(
          api_client: T.nilable(::ZitadelClient::ApiClient),
          config: ::ZitadelClient::Configuration,
          authenticator: T.nilable(::ZitadelClient::Auth::Authenticator),
          scheme_authenticators: T::Hash[String, ::ZitadelClient::Auth::Authenticator]
        ).void
      end
      def initialize(api_client = T.unsafe(nil), config = T.unsafe(nil), authenticator = T.unsafe(nil), scheme_authenticators = T.unsafe(nil)); end

      DELETE_VARIABLE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig { params(project_id: String, variable_name: String, options: T.nilable(Options::DeleteVariableOptions)).void }
      def delete_variable(project_id, variable_name, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          variable_name: String,
          options: T.nilable(Options::DeleteVariableOptions)
        ).returns(::ZitadelClient::ApiResult[NilClass])
      end
      def delete_variable_with_http_info(project_id, variable_name, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          variable_name: String,
          options: T.nilable(Options::DeleteVariableOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def delete_variable_as_request(project_id, variable_name, options = T.unsafe(nil)); end

      GET_VARIABLE_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          variable_name: String,
          options: T.nilable(Options::GetVariableOptions)
        ).returns(Models::VariableByKind)
      end
      def get_variable(project_id, variable_name, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          variable_name: String,
          options: T.nilable(Options::GetVariableOptions)
        ).returns(::ZitadelClient::ApiResult[Models::VariableByKind])
      end
      def get_variable_with_http_info(project_id, variable_name, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          variable_name: String,
          options: T.nilable(Options::GetVariableOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def get_variable_with_streaming_response(project_id, variable_name, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          variable_name: String,
          options: T.nilable(Options::GetVariableOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def get_variable_as_request(project_id, variable_name, options = T.unsafe(nil)); end

      LIST_VARIABLES_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListVariablesOptions)
        ).returns(T::Hash[String, Models::VariableByKind])
      end
      def list_variables(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListVariablesOptions)
        ).returns(::ZitadelClient::ApiResult[T::Hash[String, Models::VariableByKind]])
      end
      def list_variables_with_http_info(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListVariablesOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def list_variables_with_streaming_response(project_id, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          options: T.nilable(Options::ListVariablesOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def list_variables_as_request(project_id, options = T.unsafe(nil)); end

      SET_VARIABLES_METADATA = T.let(T.unsafe(nil), ::ZitadelClient::OperationMetadata)

      sig do
        params(
          project_id: String,
          request_body_param: T::Hash[String, Models::VariableInput],
          options: T.nilable(Options::SetVariablesOptions)
        ).returns(T::Hash[String, Models::VariableByKind])
      end
      def set_variables(project_id, request_body_param, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          request_body_param: T::Hash[String, Models::VariableInput],
          options: T.nilable(Options::SetVariablesOptions)
        ).returns(::ZitadelClient::ApiResult[T::Hash[String, Models::VariableByKind]])
      end
      def set_variables_with_http_info(project_id, request_body_param, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          request_body_param: T::Hash[String, Models::VariableInput],
          options: T.nilable(Options::SetVariablesOptions)
        ).returns(::ZitadelClient::ByteStream)
      end
      def set_variables_with_streaming_response(project_id, request_body_param, options = T.unsafe(nil)); end

      sig do
        params(
          project_id: String,
          request_body_param: T::Hash[String, Models::VariableInput],
          options: T.nilable(Options::SetVariablesOptions)
        ).returns(::ZitadelClient::BuiltRequest)
      end
      def set_variables_as_request(project_id, request_body_param, options = T.unsafe(nil)); end
    end
  end
end
