/**
 * policies under `.zitadel/policies/`, the password and sign-up
 * policies `setup` writes, and their test files.
 */
export { Policies } from "@/lib/zitadel/resources/policies/collection";
export { PasswordPolicy } from "@/lib/zitadel/resources/policies/password";
export { Policy } from "@/lib/zitadel/resources/policies/policy";
export { SignupPolicy } from "@/lib/zitadel/resources/policies/signup";
export { PolicyTest } from "@/lib/zitadel/resources/policies/suite";
export {
  AUTHENTICATION_POLICY_NAME,
  CLIENT_ADMISSION_POLICY_NAME,
  PASSWORD_POLICY_NAME,
  POLICY_FILE_SUFFIX,
  POLICY_TEST_SUFFIX,
  type PasswordMinLength,
  type PolicyCase,
  type PolicyCaseResult,
  type PolicyConfig,
  type PolicyExpectation,
  type PolicyName,
  SIGN_UP_POLICY_NAME,
} from "@/lib/zitadel/resources/policies/types";
