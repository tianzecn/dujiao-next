<template>
  <BlogDetail :blog-label="t('kyc.guides')" />
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import BlogDetail from '@/views/BlogDetail.vue'

const { t } = useI18n()
</script>
