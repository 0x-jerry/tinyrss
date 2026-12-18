<script setup lang="ts">
import { RouterView, useRouter } from 'vue-router'
import { useStore } from './store'
import { installStore } from './store/install'
import ToastRoot from './components/shared/ToastRoot.vue'

const router = useRouter()

const { auth } = useStore()

installStore.init()

// Bounce to /login whenever a logout happens (user-initiated or a 401 from the
// api client calls auth.logout). The router guard handles initial nav.
auth.setLogoutHandler(() => {
  if (router.currentRoute.value.path !== '/login') router.replace('/login')
})
</script>

<template>
  <div class="app">
    <RouterView />
    <ToastRoot />
  </div>
</template>

<style>
.app {
  height: 100%;
}
</style>
