<template>
  <RouterLink :to="'/blog/' + post.slug" class="kyc-panel group flex min-w-0 flex-col overflow-hidden hover:border-primary">
    <img v-if="post.thumbnail" :src="getImageUrl(post.thumbnail)" class="h-44 w-full object-cover" alt="" />
    <div v-else class="cover flex h-36 items-center justify-center gap-4" :class="{ blue: after }" aria-hidden="true">
      <div class="sheet">
        <component :is="after ? ShieldCheck : ScanFace" class="size-10" :stroke-width="1.5" />
        <div><b>{{ t(coverLabel) }}</b><i></i><i></i></div>
      </div>
    </div>
    <div class="flex flex-1 flex-col gap-3 p-5 md:p-6">
      <time class="text-xs text-muted-foreground">{{ new Date(post.published_at).toLocaleDateString(locale) }}</time>
      <h2 class="text-lg font-bold leading-snug group-hover:text-primary">{{ getLocalizedText(post.title) }}</h2>
      <p class="mb-2 text-sm leading-relaxed text-muted-foreground">{{ getLocalizedText(post.summary) }}</p>
      <span class="mt-auto inline-flex items-center gap-2 text-sm font-semibold text-primary">{{ t('blog.readMore') }}<ArrowRight class="size-4" /></span>
    </div>
  </RouterLink>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { ArrowRight, ScanFace, ShieldCheck } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { useLocalized } from '@/composables/useProduct'
import { getImageUrl } from '@/utils/image'

const props = defineProps<{ post: { slug: string; title: Record<string, string>; summary?: Record<string, string>; published_at: string; thumbnail?: string } }>()
const { t, locale } = useI18n()
const { getLocalizedText } = useLocalized()
const after = computed(() => props.post.slug === 'claude-kyc-guide')
const coverLabel = computed(() => {
  if (after.value) return 'kyc.after'
  return props.post.slug === 'kyc-type-check' ? 'kyc.before' : 'kyc.guides'
})
</script>

<style scoped>
.cover { background: linear-gradient(130deg, #fffaf4, #f4e3d4); color: #a84620; }
.blue { background: linear-gradient(135deg, #f5f8ff, #dce6fa); color: #2248a4; }
.sheet {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 20px 24px;
  background: #ffffffdf;
  border-radius: 10px;
  box-shadow: 0 12px 20px -8px #48301d33;
  transform: rotate(-5deg);
}
.blue .sheet { transform: rotate(4deg); }
.sheet i { display: block; margin-top: 6px; width: 90px; height: 4px; border-radius: 4px; background: currentColor; opacity: .2; }
.sheet i:last-child { width: 60px; }
</style>
