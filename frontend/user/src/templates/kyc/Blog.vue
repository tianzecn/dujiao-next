<template>
  <div class="kyc-wrap min-h-[75vh] pb-20 pt-28">
    <div class="mb-8 flex flex-wrap items-end justify-between gap-6">
      <div>
        <p class="kyc-label">{{ t('kyc.guideLabel') }}</p>
        <h1 class="my-3 text-4xl font-bold">{{ t('kyc.guides') }}</h1>
        <p class="text-muted-foreground">{{ t('kyc.intro') }}</p>
      </div>
      <label class="kyc-panel flex items-center gap-3 px-4 py-3 text-sm focus-within:outline-2 focus-within:outline-primary">
        <Search class="size-4" />
        <input v-model="searchKeyword" type="search" :placeholder="t('blog.searchPlaceholder')" :aria-label="t('blog.searchPlaceholder')" class="outline-none" />
      </label>
    </div>
    <p v-if="loading">{{ t('common.loading') }}</p>
    <div v-else-if="posts.length" class="grid gap-6 md:grid-cols-2">
      <GuideCard v-for="post in posts" :key="post.id" :post="post" />
    </div>
    <p v-else>{{ t(searchKeyword.trim() ? 'blog.noResults' : 'blog.empty') }}</p>
    <PaginationNav :current-page="currentPage" :total-pages="totalPages" @change-page="changePage" />
  </div>
</template>

<script setup lang="ts">
import { Search } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import PaginationNav from '@/components/PaginationNav.vue'
import { usePostList } from '@/composables/usePostList'
import GuideCard from './GuideCard.vue'

const { t } = useI18n()
const { loading, posts, currentPage, totalPages, searchKeyword, changePage } =
  usePostList('blog', { title: () => t('kyc.guides'), canonicalPath: '/blog' })
</script>
