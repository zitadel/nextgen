import { SignUpForm } from "./sign-up-form";

export const dynamic = "force-dynamic";

export default function SignUpPage() {
  return <SignUpForm siteKey={process.env.TURNSTILE_SITE_KEY ?? ""} />;
}
