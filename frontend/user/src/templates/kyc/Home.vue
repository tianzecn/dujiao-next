<template>
  <div class="pt-[65px]">
    <section v-if="isHome" class="hero border-b" @touchstart="onBannerTouchStart" @touchend="onBannerTouchEnd">
      <div class="kyc-wrap grid items-center gap-6 py-7 md:grid-cols-[1.1fr_1fr] md:py-14">
        <div>
          <p class="text-sm font-semibold text-[var(--kyc-rust)]">{{ t('kyc.eyebrow') }}</p>
          <h1 class="my-4 text-[clamp(30px,3.4vw,48px)] font-bold leading-tight tracking-tight">{{ getLocalizedText(heroBanner?.title) || t('kyc.title') }}</h1>
          <p class="max-w-lg text-sm leading-6 md:text-base md:leading-7 text-muted-foreground">{{ getLocalizedText(heroBanner?.subtitle) || t('kyc.intro') }}</p>
          <div class="mt-5 flex flex-wrap gap-3">
            <button v-if="heroLink" class="kyc-action" @click="goToHeroLink">{{ heroPrimaryButtonText }}</button>
            <button v-else class="kyc-action" @click="catalog?.scrollIntoView({ behavior: 'smooth' })">{{ t('kyc.browse') }}</button>
            <RouterLink v-if="blogEnabled" to="/blog" class="inline-flex items-center gap-2 rounded-lg border bg-card px-4 py-2 text-sm font-semibold hover:border-primary">
              {{ t('kyc.guides') }}<ArrowRight class="size-4" />
            </RouterLink>
          </div>
          <div v-if="bannerCount > 1" class="mt-4 flex gap-2">
            <button v-for="(_, i) in banners" :key="i" class="h-2 w-6 rounded-full" :class="i === currentBannerIndex ? 'bg-primary' : 'bg-muted-foreground/40'"
              :aria-label="t('common.switchBanner', { n: i + 1 })" @click="selectHeroBanner(i)" />
          </div>
        </div>
        <img v-if="heroImage" :src="heroImage" alt="" class="max-h-64 w-full rounded-xl object-contain" />
        <HeroCards v-else class="hidden md:block" />
      </div>
    </section>

    <section ref="catalog" class="kyc-wrap grid scroll-mt-14 gap-5 py-8 md:py-11 lg:grid-cols-[190px_minmax(0,1fr)] lg:gap-8">
      <aside class="min-w-0">
        <div class="flex gap-2 overflow-x-auto lg:flex-col">
          <RouterLink :to="isHome ? '/' : '/products'" class="category" :class="{ selected: !selectedCategory }">
            <LayoutGrid class="size-4 text-primary" />{{ t('products.allCategories') }}
            <span v-if="!loading && !selectedCategory && !searchQuery" class="ml-auto text-xs text-primary">{{ total }}</span>
          </RouterLink>
          <p class="hidden px-3 pt-3 text-xs text-muted-foreground lg:block">{{ t('products.categories') }}</p>
          <RouterLink v-for="category in categories" :key="category.id" :to="'/categories/' + category.slug" class="category" :class="{ selected: selectedCategory === category.id }">
            <Asterisk class="size-5 text-orange-600" />{{ getLocalizedText(category.name) }}
          </RouterLink>
        </div>
        <div class="mt-6 hidden flex-col items-start gap-4 border-t px-3 pt-6 text-sm lg:flex">
          <RouterLink :to="orderPath" class="flex items-center gap-2 hover:text-primary"><ClipboardList class="size-4" />{{ t('kyc.orders') }}</RouterLink>
          <RouterLink v-if="blogEnabled" to="/blog" class="flex items-center gap-2 hover:text-primary"><BookOpen class="size-4" />{{ t('kyc.guides') }}</RouterLink>
        </div>
      </aside>
      <div class="min-w-0">
        <div v-if="!isHome || searchQuery || total > 3" class="mb-5 flex flex-wrap items-center justify-between gap-3">
          <h2 class="text-xl font-bold">{{ categoryName || t('nav.products') }}</h2>
          <label class="kyc-panel flex items-center gap-2 px-3 py-2 text-sm focus-within:outline-2 focus-within:outline-primary">
            <Search class="size-4" /><input v-model="searchQuery" type="search" :placeholder="t('products.searchPlaceholder')" :aria-label="t('products.searchLabel')" class="outline-none" />
          </label>
        </div>
        <p v-if="loading" class="py-14 text-center">{{ t('common.loading') }}</p>
        <p v-else-if="!products.length" class="py-14 text-center">{{ t(searchQuery ? 'products.emptyFiltered' : 'products.empty') }}</p>
        <div v-else class="grid gap-5 sm:grid-cols-2 xl:grid-cols-3">
          <RouterLink v-for="product in products" :key="product.id" :to="'/products/' + product.slug"
            class="kyc-panel group flex min-w-0 flex-col overflow-hidden transition-colors hover:border-primary">
            <div class="grid aspect-[1.55] place-items-center overflow-hidden bg-secondary" :class="{ grayscale: isSoldOut(product) }">
              <img v-if="getFirstImageUrl(product.images)" :src="getFirstImageUrl(product.images)" alt="" class="size-full object-cover transition-transform duration-300 motion-safe:group-hover:scale-105" />
              <CreditCard v-else class="size-16 text-muted-foreground" />
            </div>
            <div class="flex flex-1 flex-col p-5">
              <h2 class="text-lg font-semibold leading-snug">{{ getLocalizedText(product.title) }}</h2>
              <p class="my-2 text-sm text-muted-foreground">{{ getFulfillmentTypeLabel(product.fulfillment_type) }} · {{ getPurchaseTypeLabel(product.purchase_type) }}</p>
              <div class="mt-auto flex flex-wrap items-end justify-between gap-2 pt-3">
                <div>
                  <p class="font-bold tabular-nums"><span class="text-2xl">{{ formatPrice(displayPrice(product), '') }}</span> <small>{{ siteCurrency }}</small></p>
                  <p class="mt-1 inline-flex items-center gap-1 text-xs" :class="isSoldOut(product) ? 'text-muted-foreground' : 'text-emerald-700 dark:text-emerald-400'">
                    <span class="size-1.5 rounded-full bg-current"></span>{{ getStockStatusLabel(product) }}
                  </p>
                </div>
                <span v-if="!isSoldOut(product)" class="kyc-action">{{ t('products.quickBuy') }}</span>
              </div>
            </div>
          </RouterLink>
          <div v-if="isHome && guides.length && products.length <= 2" :class="products.length === 1 ? 'xl:col-span-2' : 'sm:col-span-2 xl:col-span-1'" class="kyc-panel flex flex-col justify-center p-6 md:p-8">
            <p class="kyc-label">{{ t('kyc.guideLabel') }}</p>
            <h2 class="mb-3 mt-2 text-xl font-bold">{{ t('kyc.guides') }}</h2>
            <RouterLink v-for="post in guides" :key="post.id" :to="'/blog/' + post.slug" class="group flex items-center gap-4 border-t py-4 last:pb-0">
              <span class="grid size-11 shrink-0 place-items-center rounded-lg bg-secondary text-[var(--kyc-rust)]"><BookOpen class="size-5" /></span>
              <div class="min-w-0">
                <h3 class="font-semibold group-hover:text-primary">{{ getLocalizedText(post.title) }}</h3>
                <p class="mt-1 line-clamp-2 text-sm text-muted-foreground">{{ getLocalizedText(post.summary) }}</p>
              </div>
              <ArrowUpRight class="ml-auto size-5 shrink-0 group-hover:text-primary" />
            </RouterLink>
          </div>
        </div>
        <PaginationNav :current-page="currentPage" :total-pages="totalPages" :loading="loading" @change-page="changePage" />
      </div>
    </section>

    <section v-if="isHome" class="border-y bg-card py-14">
      <div class="kyc-wrap">
        <p class="kyc-label">{{ t('kyc.workflow') }}</p>
        <h2 class="mb-7 mt-2 text-2xl font-bold">{{ t('kyc.steps') }}</h2>
        <ol class="grid gap-6 md:grid-cols-3">
          <li v-for="(icon, i) in [ScanFace, ShoppingBag, ClipboardCheck]" :key="i" class="border-t pt-5">
            <div class="mb-4 flex items-center gap-3 rounded-lg border bg-background px-4 py-5 text-sm font-semibold">
              <component :is="icon" class="size-5 text-[var(--kyc-rust)]" />
              <span class="font-mono text-muted-foreground">{{ String(i + 1).padStart(2, '0') }}</span>
              {{ t('kyc.step' + i) }}
            </div>
            <p class="text-sm leading-6 text-muted-foreground">{{ t('kyc.detail' + i) }}</p>
          </li>
        </ol>
      </div>
    </section>

    <section v-if="isHome" class="kyc-wrap grid gap-7 py-14 md:grid-cols-[1fr_2fr]">
      <div>
        <p class="kyc-label">{{ t('kyc.faqLabel') }}</p>
        <h2 class="mb-4 mt-2 text-2xl font-bold">{{ t('kyc.faq') }}</h2>
        <RouterLink :to="orderPath" class="inline-flex items-center gap-2 text-sm text-primary">{{ t('kyc.orders') }}<ArrowRight class="size-4" /></RouterLink>
      </div>
      <div>
        <details v-for="n in 4" :key="n" class="group border-t" :open="n === 1">
          <summary class="flex cursor-pointer items-center justify-between gap-3 py-5 font-semibold">
            {{ t('kyc.q' + n) }}<ChevronDown class="size-4 shrink-0 group-open:rotate-180" />
          </summary>
          <p class="pb-6 text-sm leading-7 text-muted-foreground">{{ t('kyc.a' + n) }}</p>
        </details>
      </div>
    </section>
    <AnnouncementModal v-if="announcement" v-model:visible="visible" :announcement="announcement" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { ArrowRight, ArrowUpRight, Asterisk, BookOpen, ChevronDown, ClipboardCheck, ClipboardList, CreditCard, LayoutGrid, ScanFace, Search, ShoppingBag } from 'lucide-vue-next'
import { postAPI } from '@/api'
import { useAppStore } from '@/stores/app'
import { useUserAuthStore } from '@/stores/userAuth'
import { useAnnouncement } from '@/composables/useAnnouncement'
import { useBannerCarousel } from '@/composables/useBannerCarousel'
import { useNavConfig } from '@/composables/useNavConfig'
import { usePageSeo } from '@/composables/usePageSeo'
import { useLocalized, useProductLabels } from '@/composables/useProduct'
import { useProductList } from '@/composables/useProductList'
import { getFirstImageUrl } from '@/utils/image'
import AnnouncementModal from '@/components/AnnouncementModal.vue'
import PaginationNav from '@/components/PaginationNav.vue'
import HeroCards from './HeroCards.vue'

const { t } = useI18n()
const route = useRoute()
const isHome = computed(() => route.name === 'home')
const auth = useUserAuthStore()
const orderPath = computed(() => auth.isAuthenticated ? '/me/orders' : '/guest/orders')
const catalog = ref<HTMLElement>()
const { getLocalizedText, siteCurrency, formatPrice } = useLocalized()
const { getFulfillmentTypeLabel, getPurchaseTypeLabel, getStockStatusLabel, isSoldOut, getCardExclusivePrice, hasPromotionPrice } = useProductLabels()
const displayPrice = (product: any) => getCardExclusivePrice(product) ?? (hasPromotionPrice(product) ? product.promotion_price_amount : product.price_amount)
const { loading, products, categories, selectedCategory, searchQuery, currentPage, totalPages, total, initialize, cleanup, changePage } =
  useProductList({ pageSize: 24, getScrollTop: () => (catalog.value?.offsetTop ?? 64) - 64 })
const categoryName = computed(() => getLocalizedText(categories.value.find(c => c.id === selectedCategory.value)?.name))
usePageSeo({ canonicalPath: () => route.path, title: () => isHome.value ? undefined : categoryName.value || t('nav.products') })

const { blogEnabled } = useNavConfig()
const guides = ref<any[]>([])
const { heroBanner, heroImage, heroLink, heroPrimaryButtonText, goToHeroLink, bannerCount, banners, currentBannerIndex, selectHeroBanner,
  loadBanners, stopHeroAutoPlay, onBannerTouchStart, onBannerTouchEnd } = useBannerCarousel()
const { shouldShow } = useAnnouncement()
const announcement = useAppStore().config?.announcement
const visible = ref(isHome.value && shouldShow(announcement))
onMounted(async () => {
  void initialize()
  if (!isHome.value) return
  void loadBanners()
  if (blogEnabled.value) {
    try {
      const response = await postAPI.list({ type: 'blog', page: 1, page_size: 2 })
      guides.value = response.data.data || []
    } catch (error) {
      console.error('Failed to load guides', error)
    }
  }
})
onUnmounted(() => {
  cleanup()
  stopHeroAutoPlay()
})
</script>

<style scoped>
.hero { background: radial-gradient(ellipse at 75% 40%, #ede6dbb3, transparent 56%), linear-gradient(100deg, #fffcf6, #f5f2eb); }
.dark .hero { background: radial-gradient(ellipse at 75% 40%, #473228, #211f1e 65%); }
.category { display: flex; align-items: center; gap: 10px; padding: 11px 13px; flex-shrink: 0; border: 1px solid transparent; border-radius: 8px; font-size: 14px; }
.category:hover { color: var(--ui-accent); }
.category.selected { background: var(--ui-bg-elevated); border-color: var(--ui-border); font-weight: 600; box-shadow: 0 2px 5px #34231708; }
summary::-webkit-details-marker { display: none; }
</style>
