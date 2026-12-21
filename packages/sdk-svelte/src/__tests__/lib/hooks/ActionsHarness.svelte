<script lang="ts">
  import {
    useMyAccessTokens,
    useMyConsents,
    useMyPasskeys,
    useMyProfile,
    useMySessions,
  } from "../../../lib/hooks/me";

  const profile = useMyProfile();
  const sessions = useMySessions();
  const passkeys = useMyPasskeys();
  const consents = useMyConsents();
  const tokens = useMyAccessTokens();
</script>

<ul>
  <li data-profile-update>{typeof profile.update}</li>
  <li data-sessions-sign-out>{typeof sessions.signOut}</li>
  <li data-passkeys-add>{typeof passkeys.add}</li>
  <li data-passkeys-rename>{typeof passkeys.rename}</li>
  <li data-passkeys-remove>{typeof passkeys.remove}</li>
  <li data-consents-refresh>{typeof consents.refresh}</li>
  <li data-consents-remove>{typeof consents.remove}</li>
  <li data-tokens-remove>{typeof tokens.remove}</li>
</ul>
