import { startSignIn } from "../actions";
import { SignInForm } from "./sign-in-form";

export const dynamic = "force-dynamic";

export default async function SignInPage() {
  return <SignInForm start={await startSignIn()} />;
}
