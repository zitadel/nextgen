<script setup lang="ts">
// zitadel-cli: managed-file v1
import { onMounted } from "vue";
import { ZitadelLogin, ZitadelSession } from "@zitadel/sdk-vue";

const path = window.location.pathname;

onMounted(() => {
  if (path === "/") {
    window.location.replace("/login");
  }
});
</script>

<template>
  <div
    v-if="path.startsWith('/profile')"
    style="position:fixed;inset:0;overflow:auto;display:flex;align-items:center;justify-content:center;padding:48px;box-sizing:border-box;background:#0f0f11;color-scheme:dark"
  >
    <ZitadelSession postSignOutUrl="/login" />
  </div>
  <div
    v-else-if="path.startsWith('/register')"
    style="position:fixed;inset:0;overflow:auto;display:flex;align-items:center;justify-content:center;padding:48px;box-sizing:border-box;background:#0f0f11;color-scheme:dark"
  >
    <ZitadelLogin purpose="register" postSignInUrl="/profile" />
  </div>
  <div v-else-if="path !== '/'" style="position:fixed;inset:0;overflow:auto;display:flex;align-items:center;justify-content:center;padding:48px;box-sizing:border-box;background:#0f0f11;color-scheme:dark">
    <ZitadelLogin purpose="login" postSignInUrl="/profile" />
  </div>
</template>
