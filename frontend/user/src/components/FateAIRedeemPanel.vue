<template>
  <section v-if="hasFateAI" class="theme-float rounded-[22px] bg-card border p-5 md:p-6 space-y-5">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="text-[17px] font-bold flex items-center gap-2">
          <ShieldCheck class="w-5 h-5 text-primary" />
          {{ t('fateaiRedeem.title') }}
        </h2>
        <p class="text-xs text-muted-foreground mt-1">{{ t('fateaiRedeem.subtitle') }}</p>
      </div>
      <Button size="sm" variant="outline" :disabled="loading" @click="loadData">
        <RefreshCw class="w-3.5 h-3.5 mr-1.5" :class="{ 'animate-spin': loading }" />
        {{ t('fateaiRedeem.refreshAll') }}
      </Button>
    </div>

    <!-- 购卡任务进行中或异常提示 -->
    <div v-if="pendingOrFailedPurchases.length" class="space-y-2.5">
      <div
        v-for="p in pendingOrFailedPurchases"
        :key="`purchase-${p.id}`"
        class="rounded-xl border bg-secondary/40 px-4 py-3 text-sm flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2"
      >
        <div>
          <span class="font-medium">{{ p.fateai_sku || p.fateai_product_id }}</span>
          <span class="text-xs text-muted-foreground ml-2">× {{ p.quantity }}</span>
          <p v-if="p.status === 'pending' || p.status === 'purchasing'" class="text-xs text-muted-foreground mt-1">
            {{ t('fateaiRedeem.purchasingHint') }}
          </p>
          <p v-else class="text-xs text-destructive mt-1">
            {{ t('fateaiRedeem.purchasePausedHint') }}
          </p>
        </div>
        <Badge :variant="p.status === 'pending' || p.status === 'purchasing' ? 'secondary' : 'destructive'" size="sm">
          {{ purchaseStatusLabel(p.status) }}
        </Badge>
      </div>
    </div>

    <!-- 卡密列表与核销操作 -->
    <div v-if="cards.length" class="space-y-4">
      <div
        v-for="card in cards"
        :key="`card-${card.id}`"
        class="rounded-2xl border bg-secondary/35 p-4 md:p-5 space-y-4"
      >
        <div class="flex flex-col sm:flex-row sm:items-start sm:justify-between gap-3">
          <div class="space-y-1.5 min-w-0">
            <div class="flex flex-wrap items-center gap-2">
              <span class="text-xs font-semibold text-muted-foreground">
                {{ t('fateaiRedeem.cardLabel', { seq: card.seq }) }}
              </span>
              <Badge v-if="card.fateai_sku" variant="neutral" size="sm">{{ card.fateai_sku }}</Badge>
              <Badge :variant="stateBadgeVariant(card.redeem_state)" size="sm">
                {{ stateLabel(card.redeem_state) }}
              </Badge>
            </div>
            <div class="flex flex-wrap items-center gap-2 pt-0.5">
              <code class="rounded-lg bg-background border px-3 py-1.5 text-sm font-mono font-semibold tracking-wide break-all">
                {{ card.card_code }}
              </code>
              <Button size="sm" variant="outline" @click="copyCode(card)">
                <Check v-if="copiedCardId === card.id" class="w-3.5 h-3.5 mr-1" />
                <Copy v-else class="w-3.5 h-3.5 mr-1" />
                {{ copiedCardId === card.id ? t('fateaiRedeem.copied') : t('fateaiRedeem.copyCode') }}
              </Button>
            </div>
          </div>

          <Button
            v-if="card.redeem_state !== 'not_submitted'"
            size="sm"
            variant="ghost"
            :disabled="refreshingCardId === card.id"
            @click="refreshCard(card)"
          >
            <RefreshCw class="w-3.5 h-3.5 mr-1" :class="{ 'animate-spin': refreshingCardId === card.id }" />
            {{ t('fateaiRedeem.refreshCard') }}
          </Button>
        </div>

        <!-- 核销结果信息 -->
        <div
          v-if="card.redeemed_account || card.submitted_account || card.redeem_message || card.last_error_message"
          class="rounded-xl bg-background/80 border px-3.5 py-2.5 text-xs space-y-1"
        >
          <div v-if="card.redeemed_account || card.submitted_account" class="text-muted-foreground">
            {{ t('fateaiRedeem.accountSummary') }}：<span class="text-foreground font-medium">{{ card.redeemed_account || card.submitted_account }}</span>
          </div>
          <div v-if="card.redeemed_at" class="text-muted-foreground">
            {{ t('fateaiRedeem.redeemedAtLabel') }}：<span class="text-foreground">{{ formatTime(card.redeemed_at) }}</span>
          </div>
          <div v-if="card.redeem_message" :class="card.redeem_state === 'failed' || card.redeem_state === 'rejected' ? 'text-destructive' : 'text-foreground'">
            {{ t('fateaiRedeem.messageLabel') }}：{{ card.redeem_message }}
          </div>
          <div v-else-if="card.last_error_message" class="text-destructive">
            {{ t('fateaiRedeem.messageLabel') }}：{{ card.last_error_message }}
          </div>
        </div>

        <!-- 处理中提示 -->
        <div
          v-if="card.redeem_state === 'submitting' || card.redeem_state === 'queued' || card.redeem_state === 'processing'"
          class="text-xs text-muted-foreground flex items-center gap-2"
        >
          <RefreshCw class="w-3.5 h-3.5 animate-spin text-primary" />
          {{ t('fateaiRedeem.processingHint') }}
        </div>

        <!-- 自助提交 / 失败重试表单 -->
        <div v-if="card.can_submit" class="rounded-xl border bg-background p-4 space-y-3">
          <div class="text-sm font-semibold">
            {{ card.attempt_count > 0 ? t('fateaiRedeem.retryFormTitle') : t('fateaiRedeem.submitFormTitle') }}
          </div>
          <p class="text-xs text-muted-foreground">
            {{ card.attempt_count > 0 ? t('fateaiRedeem.retryFormHint') : t('fateaiRedeem.submitFormHint') }}
          </p>
          <div class="grid gap-3 md:grid-cols-2">
            <div class="space-y-1.5">
              <Label class="text-xs">{{ t('fateaiRedeem.accountLabel') }}</Label>
              <Input
                v-model="ensureForm(card).account"
                :placeholder="t('fateaiRedeem.accountPlaceholder')"
                autocomplete="email"
              />
            </div>
            <div class="space-y-1.5">
              <Label class="text-xs">{{ t('fateaiRedeem.linkLabel') }}</Label>
              <Input
                v-model="ensureForm(card).link"
                :placeholder="t('fateaiRedeem.linkPlaceholder')"
                autocomplete="off"
              />
            </div>
          </div>
          <Alert v-if="cardErrors[card.id]" variant="destructive">
            <AlertDescription class="text-xs">{{ cardErrors[card.id] }}</AlertDescription>
          </Alert>
          <div class="flex items-center justify-end">
            <Button
              size="sm"
              :disabled="submittingCardId === card.id"
              @click="submitRedeem(card)"
            >
              {{ submittingCardId === card.id ? t('fateaiRedeem.submitting') : (card.attempt_count > 0 ? t('fateaiRedeem.retrySubmitBtn') : t('fateaiRedeem.submitBtn')) }}
            </Button>
          </div>
        </div>

        <!-- 最近核销尝试记录 -->
        <details v-if="card.attempts && card.attempts.length" class="text-xs text-muted-foreground">
          <summary class="cursor-pointer select-none font-medium hover:text-foreground">
            {{ t('fateaiRedeem.attemptsTitle', { count: card.attempts.length }) }}
          </summary>
          <div class="mt-2 space-y-2">
            <div
              v-for="attempt in card.attempts"
              :key="`attempt-${card.id}-${attempt.attemptId}`"
              class="rounded-lg border bg-background/70 px-3 py-2 flex flex-col gap-1"
            >
              <div class="flex flex-wrap items-center justify-between gap-2">
                <span class="font-medium text-foreground">#{{ attempt.attemptId }} · {{ attempt.account }}</span>
                <span>{{ attempt.phase }}<template v-if="attempt.outcome"> / {{ attempt.outcome }}</template></span>
              </div>
              <div v-if="attempt.maskedLink" class="font-mono break-all opacity-80">{{ attempt.maskedLink }}</div>
              <div v-if="attempt.message" class="text-foreground">{{ attempt.message }}</div>
              <div v-if="attempt.createdAt">{{ formatTime(attempt.createdAt) }}</div>
            </div>
          </div>
        </details>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Copy, RefreshCw, ShieldCheck } from 'lucide-vue-next'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { guestOrderAPI, userOrderAPI } from '@/api/order'

interface RedeemAttempt {
  attemptId: number
  account: string
  maskedLink: string
  phase: string
  outcome?: string | null
  message?: string
  createdAt?: string | null
}

interface FateAICard {
  id: number
  seq: number
  fateai_product_id: string
  fateai_sku: string
  card_code: string
  card_status: string
  redeem_state: string
  retryable: boolean
  can_submit: boolean
  attempt_count: number
  submitted_account?: string
  redeemed_account?: string
  redeemed_at?: string
  redeem_message?: string
  last_error_message?: string
  attempts?: RedeemAttempt[]
}

interface FateAIPurchaseSummary {
  id: number
  fateai_product_id: string
  fateai_sku: string
  quantity: number
  status: string
  checkout_account?: string
}

const props = defineProps<{
  orderNo?: string
  orderStatus?: string
  guestAuth?: { email?: string; order_password?: string } | null
}>()

const { t } = useI18n()
const loading = ref(false)
const hasFateAI = ref(false)
const purchases = ref<FateAIPurchaseSummary[]>([])
const cards = ref<FateAICard[]>([])
const copiedCardId = ref<number | null>(null)
const submittingCardId = ref<number | null>(null)
const refreshingCardId = ref<number | null>(null)
const cardForms = reactive<Record<number, { account: string; link: string }>>({})
const cardErrors = reactive<Record<number, string>>({})

let pollTimer: ReturnType<typeof setTimeout> | null = null

const pendingOrFailedPurchases = computed(() =>
  purchases.value.filter((p) => p.status !== 'purchased')
)

const shouldAutoPoll = computed(() => {
  if (!hasFateAI.value) return false
  const hasPendingPurchase = purchases.value.some((p) => p.status === 'pending' || p.status === 'purchasing')
  const hasActiveCard = cards.value.some((c) => ['submitting', 'queued', 'processing'].includes(c.redeem_state))
  return hasPendingPurchase || hasActiveCard
})

const ensureForm = (card: FateAICard): { account: string; link: string } => {
  let entry = cardForms[card.id]
  if (!entry) {
    const checkoutAccount = purchases.value.find((p) => p.checkout_account)?.checkout_account || ''
    entry = {
      account: card.submitted_account || checkoutAccount || '',
      link: '',
    }
    cardForms[card.id] = entry
  }
  return entry
}

const stopPolling = () => {
  if (pollTimer) {
    clearTimeout(pollTimer)
    pollTimer = null
  }
}

const schedulePollIfNeeded = () => {
  stopPolling()
  if (!shouldAutoPoll.value) return
  pollTimer = setTimeout(() => {
    void loadData(true)
  }, 8000)
}

const loadData = async (silent = false) => {
  const orderNo = (props.orderNo || '').trim()
  if (!orderNo || props.orderStatus === 'pending_payment' || props.orderStatus === 'canceled') {
    hasFateAI.value = false
    stopPolling()
    return
  }
  if (props.guestAuth && (!props.guestAuth.email || !props.guestAuth.order_password)) {
    return
  }

  if (!silent) loading.value = true
  try {
    const res = props.guestAuth
      ? await guestOrderAPI.getFateAI(orderNo, props.guestAuth)
      : await userOrderAPI.getFateAI(orderNo)
    const data = res?.data?.data
    hasFateAI.value = Boolean(data?.has_fateai)
    purchases.value = Array.isArray(data?.purchases) ? data.purchases : []
    cards.value = Array.isArray(data?.cards) ? data.cards : []
    cards.value.forEach((card) => {
      ensureForm(card)
    })
    schedulePollIfNeeded()
  } catch {
    if (!silent) hasFateAI.value = false
  } finally {
    if (!silent) loading.value = false
  }
}

const submitRedeem = async (card: FateAICard) => {
  const orderNo = (props.orderNo || '').trim()
  const form = ensureForm(card)
  const account = form.account.trim()
  const link = form.link.trim()
  if (!account || (!link.startsWith('https://') && !link.startsWith('http://'))) {
    cardErrors[card.id] = t('fateaiRedeem.validationError')
    return
  }

  cardErrors[card.id] = ''
  submittingCardId.value = card.id
  try {
    const res = props.guestAuth
      ? await guestOrderAPI.submitFateAIRedeem(orderNo, card.id, { ...props.guestAuth, account, link })
      : await userOrderAPI.submitFateAIRedeem(orderNo, card.id, { account, link })
    const updated = res?.data?.data as FateAICard | undefined
    if (updated) {
      const idx = cards.value.findIndex((c) => c.id === card.id)
      if (idx >= 0) cards.value[idx] = updated
      form.link = ''
    } else {
      await loadData(true)
    }
    schedulePollIfNeeded()
  } catch (err: any) {
    cardErrors[card.id] = err?.response?.data?.msg || err?.message || t('fateaiRedeem.submitFailed')
    await loadData(true)
  } finally {
    submittingCardId.value = null
  }
}

const refreshCard = async (card: FateAICard) => {
  const orderNo = (props.orderNo || '').trim()
  if (!orderNo) return
  refreshingCardId.value = card.id
  try {
    const res = props.guestAuth
      ? await guestOrderAPI.refreshFateAICard(orderNo, card.id, props.guestAuth)
      : await userOrderAPI.refreshFateAICard(orderNo, card.id)
    const updated = res?.data?.data as FateAICard | undefined
    if (updated) {
      const idx = cards.value.findIndex((c) => c.id === card.id)
      if (idx >= 0) cards.value[idx] = updated
    }
    schedulePollIfNeeded()
  } catch {
    // 静默忽略手动刷新失败
  } finally {
    refreshingCardId.value = null
  }
}

const copyCode = async (card: FateAICard) => {
  try {
    await navigator.clipboard.writeText(card.card_code)
    copiedCardId.value = card.id
    setTimeout(() => {
      if (copiedCardId.value === card.id) copiedCardId.value = null
    }, 2000)
  } catch {
    // ignore
  }
}

const purchaseStatusLabel = (status: string) => {
  const key = `fateaiRedeem.purchaseStatuses.${status}`
  const text = t(key)
  return text === key ? status : text
}

const stateLabel = (state: string) => {
  const key = `fateaiRedeem.states.${state}`
  const text = t(key)
  return text === key ? state : text
}

const stateBadgeVariant = (state: string) => {
  if (state === 'succeeded') return 'success'
  if (['failed', 'rejected', 'voided'].includes(state)) return 'destructive'
  if (['queued', 'processing', 'submitting', 'manual_review'].includes(state)) return 'warning'
  return 'neutral'
}

const formatTime = (raw?: string | null) => {
  if (!raw) return '-'
  const d = new Date(raw)
  if (Number.isNaN(d.getTime())) return raw
  return d.toLocaleString()
}

watch(
  () => [props.orderNo, props.orderStatus, props.guestAuth?.email, props.guestAuth?.order_password],
  () => {
    void loadData()
  },
  { immediate: true }
)

onBeforeUnmount(() => {
  stopPolling()
})
</script>
