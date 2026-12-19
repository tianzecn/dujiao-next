<template>
  <div class="kyc flex min-h-screen flex-col bg-background text-foreground">
    <Navbar :blog-label="t('kyc.guides')" />
    <main class="flex-1"><slot /></main>
    <footer class="bg-[#151619] pb-20 pt-8 text-sm text-zinc-400 lg:pb-8">
      <div class="kyc-wrap">
        <div class="flex flex-wrap items-center justify-between gap-5 border-b border-white/10 pb-5">
          <RouterLink to="/" class="flex items-center gap-2 text-lg font-semibold text-white">
            <img :src="brandLogo || '/kyc.svg'" alt="" class="h-7" />{{ brandSiteName }}
          </RouterLink>
          <div class="flex flex-wrap gap-x-6 gap-y-3">
            <RouterLink v-for="item in quickLinks" :key="item.path" :to="item.path">
              {{ item.path === '/blog' ? t('kyc.guides') : t(item.label) }}
            </RouterLink>
            <RouterLink :to="auth.isAuthenticated ? '/me/orders' : '/guest/orders'">{{ t('kyc.orders') }}</RouterLink>
            <a v-if="contact?.support_url" :href="contact.support_url">{{ t('footer.supportUrl') }}</a>
            <a v-if="contact?.email" :href="'mailto:' + contact.email">{{ t('footer.email') }}</a>
            <a v-for="link in footerLinks" :key="link.name" :href="link.url || undefined">{{ link.name }}</a>
          </div>
        </div>
        <div class="mt-5 flex flex-wrap justify-between gap-4 text-xs">
          <p>© {{ currentYear }} {{ brandSiteName }} · {{ t('kyc.disclaimer') }}</p>
          <div class="flex gap-5">
            <RouterLink to="/privacy">{{ t('footer.privacy') }}</RouterLink>
            <RouterLink to="/terms">{{ t('footer.terms') }}</RouterLink>
          </div>
        </div>
      </div>
    </footer>
    <BackToTop />
    <MobileBottomNav />
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Navbar from '@/components/Navbar.vue'
import BackToTop from '@/components/BackToTop.vue'
import MobileBottomNav from '@/components/MobileBottomNav.vue'
import { useFooterConfig } from '@/composables/useFooterConfig'
import { useUserAuthStore } from '@/stores/userAuth'

const { t } = useI18n()
const auth = useUserAuthStore()
const { brandLogo, brandSiteName, currentYear, quickLinks, contact, footerLinks } = useFooterConfig({ includeNotice: true })
</script>

<style>
.kyc {
  --ui-bg-page: #f7f5f1;
  --ui-bg-elevated: #fffefd;
  --ui-bg-soft: #f3f0eb;
  --ui-border: #e6e1d9;
  --ui-text-primary: #17181b;
  --ui-text-muted: #66645f;
  --ui-accent: #1955ec;
  --ui-accent-hover: #1341c3;
  --kyc-rust: #b54b25;
  font-family: Inter, -apple-system, BlinkMacSystemFont, "PingFang TC", "Microsoft YaHei", sans-serif;
}
.dark .kyc {
  --ui-bg-page: #191919;
  --ui-bg-elevated: #232323;
  --ui-bg-soft: #302d2b;
  --ui-border: #403e3b;
  --ui-text-primary: #faf9f6;
  --ui-text-muted: #bcb8b4;
  --ui-accent: #779eff;
  --kyc-rust: #ffa982;
}
.kyc .kyc-wrap, .kyc > nav > .container { width: min(100%, 1336px); max-width: none; margin-inline: auto; padding-inline: clamp(18px, 4vw, 52px); }
.kyc > nav:first-child { background-color: var(--ui-bg-elevated); padding-block: 12px; }
.kyc > nav .theme-wordmark {
  gap: 8px;
  padding: 0;
  background: transparent;
  border: 0;
  color: var(--ui-text-primary);
}
.kyc > nav .theme-wordmark:not(:focus-visible) { box-shadow: none; }
.kyc article > nav a { white-space: nowrap; }
.kyc article .prose a { color: var(--ui-accent); text-decoration: underline; text-underline-offset: 3px; }
.kyc > nav .theme-wordmark-text { font-size: 20px; }
.kyc > nav a.router-link-active:not(.theme-wordmark) { color: var(--ui-accent); }
.kyc > nav:first-child a:not(.theme-wordmark) { border-radius: 7px; }
.kyc > footer a:hover { color: white; }
.kyc .theme-float, .kyc .kyc-panel {
  border: 1px solid var(--ui-border);
  border-radius: 12px;
  box-shadow: 0 2px 5px #34231706, 0 1px 2px #34231705;
  background-color: var(--ui-bg-elevated);
}
.kyc a.kyc-panel:hover { border-color: var(--ui-accent); }
.kyc .kyc-action {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 11px 20px;
  border-radius: 8px;
  font-weight: 600;
  font-size: 14px;
  background: #1955ec;
  color: white;
  box-shadow: 0 5px 12px #1955ec26;
}
.kyc .kyc-action:hover { background: #1445c7; }
.kyc .kyc-label { font: 600 12px/1.5 ui-monospace, monospace; letter-spacing: .08em; color: var(--kyc-rust); }
</style>
