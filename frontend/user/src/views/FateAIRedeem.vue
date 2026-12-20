<template>
  <div class="min-h-screen bg-background text-foreground pt-24 pb-16">
    <div class="container mx-auto max-w-3xl px-4">
      <div class="mb-8 text-center">
        <p class="text-sm font-semibold tracking-[0.18em] text-primary">{{ t('fateaiPublic.eyebrow') }}</p>
        <h1 class="mt-3 text-3xl font-bold tracking-tight md:text-4xl">{{ t('fateaiPublic.title') }}</h1>
        <p class="mx-auto mt-3 max-w-xl text-sm leading-6 text-muted-foreground">{{ t('fateaiPublic.subtitle') }}</p>
      </div>

      <form class="theme-float rounded-[22px] border bg-card p-5 shadow-sm md:p-8" @submit.prevent="submit">
        <div class="space-y-2">
          <Label for="fateai-card-code">{{ t('fateaiPublic.cardCodeLabel') }}</Label>
          <Input id="fateai-card-code" v-model="form.cardCode" autocomplete="off" :placeholder="t('fateaiPublic.cardCodePlaceholder')" required />
          <p class="text-xs text-muted-foreground">{{ t('fateaiPublic.cardCodeHint') }}</p>
        </div>

        <div class="mt-6 space-y-2">
          <Label for="fateai-account">{{ t('fateaiPublic.accountLabel') }}</Label>
          <Input id="fateai-account" v-model="form.account" type="text" autocomplete="email" :placeholder="t('fateaiPublic.accountPlaceholder')" required />
          <p class="text-xs text-muted-foreground">{{ t('fateaiPublic.accountHint') }}</p>
        </div>

        <div class="mt-6 space-y-2">
          <div class="flex items-center justify-between gap-3">
            <Label for="fateai-link">{{ t('fateaiPublic.linkLabel') }}</Label>
            <span class="text-xs text-muted-foreground">{{ t('fateaiPublic.linkHelp') }}</span>
          </div>
          <Textarea id="fateai-link" v-model="form.link" rows="4" autocomplete="off" :placeholder="t('fateaiPublic.linkPlaceholder')" required />
          <p class="text-xs leading-5 text-muted-foreground">{{ t('fateaiPublic.linkHint') }}</p>
        </div>

        <Alert v-if="error" variant="destructive" class="mt-6">
          <AlertDescription>{{ error }}</AlertDescription>
        </Alert>
        <Alert v-if="result" class="mt-6">
          <AlertDescription>
            <span class="font-semibold">{{ t('fateaiPublic.resultTitle') }}</span>
            <span class="ml-2">{{ stateLabel(result.state) }}</span>
            <span v-if="result.message" class="mt-1 block">{{ result.message }}</span>
          </AlertDescription>
        </Alert>

        <Button type="submit" class="mt-7 h-12 w-full" :disabled="submitting">
          {{ submitting ? t('fateaiPublic.submitting') : t('fateaiPublic.submit') }}
        </Button>
        <p class="mt-4 text-center text-xs leading-5 text-muted-foreground">{{ t('fateaiPublic.privacyHint') }}</p>
      </form>
    </div>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { userOrderAPI } from '@/api/order'

interface RedeemResult {
  state?: string
  message?: string
  redeem_state?: string
  redeem_message?: string
}

const { t } = useI18n()
const form = reactive({ cardCode: '', account: '', link: '' })
const submitting = ref(false)
const error = ref('')
const result = ref<RedeemResult | null>(null)

const stateLabel = (state?: string) => {
  const normalized = String(state || 'queued').toLowerCase()
  const key = `fateaiRedeem.states.${normalized}`
  const translated = t(key)
  return translated === key ? normalized : translated
}

const submit = async () => {
  error.value = ''
  result.value = null
  const cardCode = form.cardCode.trim()
  const account = form.account.trim()
  const link = form.link.trim()
  if (!cardCode || !account || !/^https:\/\//i.test(link)) {
    error.value = t('fateaiPublic.validationError')
    return
  }
  submitting.value = true
  try {
    const response = await userOrderAPI.publicFateAIRedeem({ card_code: cardCode, account, link })
    const data = response.data?.data || response.data
    const redeem = data?.redeem || data
    result.value = {
      state: redeem?.state || redeem?.redeem_state || 'queued',
      message: redeem?.message || redeem?.redeem_message || '',
    }
    form.link = ''
  } catch (err: any) {
    error.value = err?.response?.data?.msg || err?.response?.data?.message || err?.message || t('fateaiPublic.submitFailed')
  } finally {
    submitting.value = false
  }
}
</script>
