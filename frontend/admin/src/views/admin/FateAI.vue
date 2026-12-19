<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Badge } from '@/components/ui/badge'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import ListPagination from '@/components/ListPagination.vue'
import { confirmAction } from '@/utils/confirm'
import { formatDate, getLocalizedText } from '@/utils/format'
import { notifyError, notifySuccess } from '@/utils/notify'

interface FateAIConfigView {
  enabled: boolean
  base_url: string
  api_key_configured: boolean
  api_key_source: string
  api_key_prefix: string
  poll_interval_seconds: number
  next_since: string
  rate_limit_per_min: number
  cloudflare_blocked: boolean
  cloudflare_blocked_until?: string
  cloudflare_last_cf_ray?: string
  cloudflare_last_blocked_at?: string
  rate_limited_until?: string
  last_polled_at?: string
}

interface FateAIAccount {
  userId: number
  email: string
  balanceFen: number
  pricingTier: string
  api: {
    keyPrefix: string
    scopes: string[]
    rateLimitPerMin: number
    dailySpendLimitFen: number | null
    spentLast24hFen: number
    allowForeignCards: boolean
  }
  services: {
    shop: boolean
    wallet: boolean
    redeem: boolean
  }
}

interface FateAIUpstreamProduct {
  productId: string
  type: string
  sku: string
  name: string
  unitPriceFen: number
  standardPriceFen: number
  priceTier: string
  stockStatus: string
  maxQty: number
  available: boolean
}

interface FateAIBinding {
  id: number
  local_product_id: number
  local_sku_id: number
  fateai_product_id: string
  fateai_product_type: string
  fateai_sku: string
  fateai_product_name: string
  last_unit_price_fen: number
  max_unit_price_fen: number
  auto_redeem_enabled: boolean
  account_field_key: string
  link_field_key: string
  is_active: boolean
}

interface FateAIPurchase {
  id: number
  local_order_id: number
  local_order_no: string
  fateai_order_no?: string
  fateai_product_id: string
  fateai_sku: string
  quantity: number
  expected_unit_price_fen: number
  actual_unit_price_fen: number
  total_fen: number
  status: string
  last_error_code?: string
  last_error_message?: string
  retry_count: number
  created_at: string
}

interface FateAICard {
  id: number
  local_order_no: string
  fateai_order_no: string
  fateai_product_id: string
  fateai_sku: string
  seq: number
  card_code: string
  card_status: string
  redeem_state: string
  retryable: boolean
  can_submit: boolean
  submitted_account?: string
  redeemed_account?: string
  redeem_message?: string
  last_error_code?: string
  last_error_message?: string
  updated_at: string
}

const { t } = useI18n()
const activeTab = ref('overview')

const configView = ref<FateAIConfigView | null>(null)
const savingConfig = ref(false)
const testingAccount = ref(false)
const syncingRedeems = ref(false)
const account = ref<FateAIAccount | null>(null)

const configForm = reactive({
  enabled: true,
  base_url: 'https://fate86.com/api/v1',
  api_key: '',
  poll_interval_seconds: 15,
})

const bindings = ref<FateAIBinding[]>([])
const upstreamProducts = ref<FateAIUpstreamProduct[]>([])
const localProducts = ref<any[]>([])
const loadingBindings = ref(false)
const loadingUpstream = ref(false)

const showBindingDialog = ref(false)
const editingBindingId = ref<number | null>(null)
const savingBinding = ref(false)
const bindingForm = reactive({
  local_product_id: '',
  local_sku_id: '0',
  fateai_product_id: '',
  max_unit_price_fen: 0,
  auto_redeem_enabled: true,
  account_field_key: 'account',
  link_field_key: 'link',
  is_active: true,
  attach_optional_form_field: true,
})

const purchases = ref<FateAIPurchase[]>([])
const loadingPurchases = ref(false)
const retryingPurchaseId = ref<number | null>(null)
const purchaseFilter = reactive({ status: 'ALL', order_no: '' })
const purchasePagination = reactive({ page: 1, page_size: 20, total: 0, total_page: 1 })

const cards = ref<FateAICard[]>([])
const loadingCards = ref(false)
const refreshingCardId = ref<number | null>(null)
const cardFilter = reactive({ redeem_state: 'ALL', order_no: '', card_code: '' })
const cardPagination = reactive({ page: 1, page_size: 20, total: 0, total_page: 1 })

const showRedeemDialog = ref(false)
const redeemTargetCard = ref<FateAICard | null>(null)
const submittingRedeem = ref(false)
const redeemForm = reactive({ account: '', link: '' })

const formatFen = (fen?: number | null) => {
  if (fen === null || fen === undefined) return '-'
  return `¥${(fen / 100).toFixed(2)}`
}

const keySourceLabel = computed(() => {
  const src = configView.value?.api_key_source
  if (src === 'database') return t('fateai.config.sourceDatabase')
  if (src === 'env') return t('fateai.config.sourceEnv')
  return t('fateai.config.sourceNone')
})

const selectedLocalProduct = computed(() => {
  const pid = Number(bindingForm.local_product_id)
  return localProducts.value.find((p) => p.id === pid) || null
})

const localProductTitle = (productId: number) => {
  const p = localProducts.value.find((item) => item.id === productId)
  if (!p) return `#${productId}`
  return `${getLocalizedText(p.title) || p.slug} (#${productId})`
}

const errMsg = (err: any) => err?.response?.data?.msg || err?.response?.data?.message || err?.message || 'Error'

const loadConfig = async () => {
  try {
    const res = await adminAPI.getFateAIConfig()
    const data = res.data.data as FateAIConfigView
    configView.value = data
    configForm.enabled = data.enabled
    configForm.base_url = data.base_url || 'https://fate86.com/api/v1'
    configForm.poll_interval_seconds = data.poll_interval_seconds || 15
    configForm.api_key = ''
  } catch (err) {
    notifyError(errMsg(err))
  }
}

const saveConfig = async (clearKey = false) => {
  savingConfig.value = true
  try {
    const payload: Record<string, unknown> = {
      enabled: configForm.enabled,
      base_url: configForm.base_url.trim(),
      poll_interval_seconds: Number(configForm.poll_interval_seconds) || 15,
    }
    if (clearKey) {
      payload.clear_api_key = true
    } else if (configForm.api_key.trim()) {
      payload.api_key = configForm.api_key.trim()
    }
    const res = await adminAPI.updateFateAIConfig(payload)
    configView.value = res.data.data
    configForm.api_key = ''
    notifySuccess(t('fateai.messages.configSaved'))
  } catch (err) {
    notifyError(errMsg(err))
  } finally {
    savingConfig.value = false
  }
}

const clearBlock = async () => {
  try {
    const res = await adminAPI.clearFateAIBlock()
    configView.value = res.data.data
    notifySuccess(t('fateai.messages.blockCleared'))
  } catch (err) {
    notifyError(errMsg(err))
  }
}

const fetchAccount = async () => {
  testingAccount.value = true
  try {
    const res = await adminAPI.getFateAIAccount()
    account.value = res.data.data
    await loadConfig()
  } catch (err) {
    notifyError(errMsg(err))
  } finally {
    testingAccount.value = false
  }
}

const triggerSync = async () => {
  syncingRedeems.value = true
  try {
    const res = await adminAPI.triggerFateAISync()
    const updated = res.data.data?.updated ?? 0
    notifySuccess(t('fateai.messages.syncDone', { count: updated }))
    await Promise.all([loadConfig(), loadCards(cardPagination.page)])
  } catch (err) {
    notifyError(errMsg(err))
  } finally {
    syncingRedeems.value = false
  }
}

const loadLocalProducts = async () => {
  try {
    const res = await adminAPI.getProducts({ page: 1, page_size: 200 })
    localProducts.value = res.data.data || []
  } catch {
    localProducts.value = []
  }
}

const loadUpstreamProducts = async () => {
  loadingUpstream.value = true
  try {
    const res = await adminAPI.getFateAIUpstreamProducts()
    upstreamProducts.value = res.data.data?.products || []
  } catch (err) {
    notifyError(errMsg(err))
  } finally {
    loadingUpstream.value = false
  }
}

const loadBindings = async () => {
  loadingBindings.value = true
  try {
    const res = await adminAPI.getFateAIBindings()
    bindings.value = res.data.data || []
  } catch (err) {
    notifyError(errMsg(err))
  } finally {
    loadingBindings.value = false
  }
}

const openCreateBinding = async () => {
  editingBindingId.value = null
  bindingForm.local_product_id = localProducts.value[0] ? String(localProducts.value[0].id) : ''
  bindingForm.local_sku_id = '0'
  bindingForm.fateai_product_id = upstreamProducts.value[0]?.productId || 'persona-single'
  bindingForm.max_unit_price_fen = 0
  bindingForm.auto_redeem_enabled = true
  bindingForm.account_field_key = 'account'
  bindingForm.link_field_key = 'link'
  bindingForm.is_active = true
  bindingForm.attach_optional_form_field = true
  showBindingDialog.value = true
  if (upstreamProducts.value.length === 0 && configView.value?.api_key_configured) {
    void loadUpstreamProducts()
  }
}

const openEditBinding = (item: FateAIBinding) => {
  editingBindingId.value = item.id
  bindingForm.local_product_id = String(item.local_product_id)
  bindingForm.local_sku_id = String(item.local_sku_id || 0)
  bindingForm.fateai_product_id = item.fateai_product_id
  bindingForm.max_unit_price_fen = item.max_unit_price_fen || 0
  bindingForm.auto_redeem_enabled = item.auto_redeem_enabled
  bindingForm.account_field_key = item.account_field_key || 'account'
  bindingForm.link_field_key = item.link_field_key || 'link'
  bindingForm.is_active = item.is_active
  bindingForm.attach_optional_form_field = false
  showBindingDialog.value = true
}

const saveBinding = async () => {
  const localProductId = Number(bindingForm.local_product_id)
  if (!localProductId || !bindingForm.fateai_product_id.trim()) return
  const matchedUpstream = upstreamProducts.value.find((p) => p.productId === bindingForm.fateai_product_id.trim())
  const payload = {
    local_product_id: localProductId,
    local_sku_id: Number(bindingForm.local_sku_id) || 0,
    fateai_product_id: bindingForm.fateai_product_id.trim(),
    fateai_product_type: matchedUpstream?.type || 'kyc_card',
    fateai_sku: matchedUpstream?.sku || '',
    fateai_product_name: matchedUpstream?.name || '',
    last_unit_price_fen: matchedUpstream?.unitPriceFen || 0,
    max_unit_price_fen: Number(bindingForm.max_unit_price_fen) || 0,
    auto_redeem_enabled: bindingForm.auto_redeem_enabled,
    account_field_key: bindingForm.account_field_key.trim() || 'account',
    link_field_key: bindingForm.link_field_key.trim() || 'link',
    is_active: bindingForm.is_active,
    attach_optional_form_field: bindingForm.attach_optional_form_field,
  }
  savingBinding.value = true
  try {
    if (editingBindingId.value) {
      await adminAPI.updateFateAIBinding(editingBindingId.value, payload)
    } else {
      await adminAPI.createFateAIBinding(payload)
    }
    showBindingDialog.value = false
    notifySuccess(t('fateai.messages.bindingSaved'))
    await loadBindings()
  } catch (err) {
    notifyError(errMsg(err))
  } finally {
    savingBinding.value = false
  }
}

const deleteBinding = async (item: FateAIBinding) => {
  const ok = await confirmAction({ description: t('fateai.bindings.deleteConfirm') })
  if (!ok) return
  try {
    await adminAPI.deleteFateAIBinding(item.id)
    notifySuccess(t('fateai.messages.bindingDeleted'))
    await loadBindings()
  } catch (err) {
    notifyError(errMsg(err))
  }
}

const attachOptionalForm = async (item: FateAIBinding) => {
  try {
    await adminAPI.attachFateAIOptionalForm(item.id)
    notifySuccess(t('fateai.messages.formAttached'))
  } catch (err) {
    notifyError(errMsg(err))
  }
}

const loadPurchases = async (page = 1) => {
  loadingPurchases.value = true
  try {
    const params: Record<string, unknown> = { page, page_size: purchasePagination.page_size }
    if (purchaseFilter.status !== 'ALL') params.status = purchaseFilter.status
    if (purchaseFilter.order_no.trim()) params.order_no = purchaseFilter.order_no.trim()
    const res = await adminAPI.getFateAIPurchases(params)
    purchases.value = res.data.data || []
    const pg = res.data.pagination
    if (pg) {
      purchasePagination.page = pg.page
      purchasePagination.total = pg.total
      purchasePagination.total_page = Math.max(1, pg.total_page)
    }
  } catch (err) {
    notifyError(errMsg(err))
  } finally {
    loadingPurchases.value = false
  }
}

const retryPurchase = async (item: FateAIPurchase) => {
  retryingPurchaseId.value = item.id
  try {
    await adminAPI.retryFateAIPurchase(item.id)
    notifySuccess(t('fateai.messages.purchaseRetried'))
    await Promise.all([loadPurchases(purchasePagination.page), loadCards(cardPagination.page)])
  } catch (err) {
    notifyError(errMsg(err))
    await loadPurchases(purchasePagination.page)
  } finally {
    retryingPurchaseId.value = null
  }
}

const loadCards = async (page = 1) => {
  loadingCards.value = true
  try {
    const params: Record<string, unknown> = { page, page_size: cardPagination.page_size }
    if (cardFilter.redeem_state !== 'ALL') params.redeem_state = cardFilter.redeem_state
    if (cardFilter.order_no.trim()) params.order_no = cardFilter.order_no.trim()
    if (cardFilter.card_code.trim()) params.card_code = cardFilter.card_code.trim()
    const res = await adminAPI.getFateAICards(params)
    cards.value = res.data.data || []
    const pg = res.data.pagination
    if (pg) {
      cardPagination.page = pg.page
      cardPagination.total = pg.total
      cardPagination.total_page = Math.max(1, pg.total_page)
    }
  } catch (err) {
    notifyError(errMsg(err))
  } finally {
    loadingCards.value = false
  }
}

const refreshCard = async (card: FateAICard) => {
  refreshingCardId.value = card.id
  try {
    await adminAPI.refreshFateAICard(card.id)
    notifySuccess(t('fateai.messages.cardRefreshed'))
    await loadCards(cardPagination.page)
  } catch (err) {
    notifyError(errMsg(err))
  } finally {
    refreshingCardId.value = null
  }
}

const openRedeemDialog = (card: FateAICard) => {
  redeemTargetCard.value = card
  redeemForm.account = card.submitted_account || ''
  redeemForm.link = ''
  showRedeemDialog.value = true
}

const submitAdminRedeem = async () => {
  if (!redeemTargetCard.value) return
  submittingRedeem.value = true
  try {
    await adminAPI.submitFateAICardRedeem(redeemTargetCard.value.id, {
      account: redeemForm.account.trim(),
      link: redeemForm.link.trim(),
    })
    showRedeemDialog.value = false
    notifySuccess(t('fateai.messages.redeemSubmitted'))
    await loadCards(cardPagination.page)
  } catch (err) {
    notifyError(errMsg(err))
  } finally {
    submittingRedeem.value = false
  }
}

const copyCardCode = async (code: string) => {
  try {
    await navigator.clipboard.writeText(code)
    notifySuccess(t('fateai.cards.copied'))
  } catch {
    notifyError(t('fateai.messages.copyFailed'))
  }
}

const purchaseStatusLabel = (status: string) => {
  const key = `fateai.purchases.statuses.${status}`
  const text = t(key)
  return text === key ? status : text
}

const cardStateLabel = (state: string) => {
  const key = `fateai.cards.states.${state}`
  const text = t(key)
  return text === key ? state : text
}

onMounted(async () => {
  await Promise.all([loadConfig(), loadLocalProducts(), loadBindings(), loadPurchases(1), loadCards(1)])
  if (configView.value?.api_key_configured && !configView.value.cloudflare_blocked) {
    void fetchAccount()
    void loadUpstreamProducts()
  }
})
</script>

<template>
  <div class="space-y-6">
    <div class="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
      <div>
        <h1 class="text-2xl font-bold tracking-tight">{{ t('fateai.title') }}</h1>
        <p class="text-sm text-muted-foreground mt-1">{{ t('fateai.subtitle') }}</p>
      </div>
      <div class="flex flex-wrap gap-2">
        <Button variant="outline" :disabled="testingAccount" @click="fetchAccount">
          {{ t('fateai.config.testAccount') }}
        </Button>
        <Button variant="outline" :disabled="syncingRedeems" @click="triggerSync">
          {{ t('fateai.config.triggerSync') }}
        </Button>
      </div>
    </div>

    <div
      v-if="configView?.cloudflare_blocked"
      class="rounded-lg border border-destructive/50 bg-destructive/10 p-4 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3"
    >
      <div class="text-sm text-destructive">
        {{ t('fateai.config.cloudflareWarning', { cfRay: configView.cloudflare_last_cf_ray || '-' }) }}
      </div>
      <Button size="sm" variant="destructive" @click="clearBlock">
        {{ t('fateai.config.clearBlock') }}
      </Button>
    </div>

    <Tabs v-model="activeTab" class="space-y-4">
      <TabsList>
        <TabsTrigger value="overview">{{ t('fateai.tabs.overview') }}</TabsTrigger>
        <TabsTrigger value="bindings">{{ t('fateai.tabs.bindings') }}</TabsTrigger>
        <TabsTrigger value="purchases">{{ t('fateai.tabs.purchases') }}</TabsTrigger>
        <TabsTrigger value="cards">{{ t('fateai.tabs.cards') }}</TabsTrigger>
      </TabsList>

      <TabsContent value="overview" class="grid gap-6 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>{{ t('fateai.config.title') }}</CardTitle>
          </CardHeader>
          <CardContent class="space-y-4">
            <div class="flex items-center justify-between">
              <Label>{{ t('fateai.config.enabled') }}</Label>
              <Switch :model-value="configForm.enabled" @update:model-value="(v) => (configForm.enabled = Boolean(v))" />
            </div>

            <div class="space-y-2">
              <Label>{{ t('fateai.config.baseUrl') }}</Label>
              <Input v-model="configForm.base_url" placeholder="https://fate86.com/api/v1" />
            </div>

            <div class="space-y-2">
              <div class="flex items-center justify-between text-xs text-muted-foreground">
                <span>{{ t('fateai.config.apiKeySource') }}：{{ keySourceLabel }}</span>
                <span v-if="configView?.api_key_prefix" class="font-mono">{{ configView.api_key_prefix }}</span>
              </div>
              <Label>{{ t('fateai.config.apiKey') }}</Label>
              <Input v-model="configForm.api_key" type="password" autocomplete="off" :placeholder="t('fateai.config.apiKeyPlaceholder')" />
            </div>

            <div class="space-y-2">
              <Label>{{ t('fateai.config.pollInterval') }}</Label>
              <Input v-model.number="configForm.poll_interval_seconds" type="number" min="10" max="30" />
            </div>

            <div class="flex flex-wrap gap-2 pt-2">
              <Button :disabled="savingConfig" @click="saveConfig(false)">
                {{ t('fateai.config.save') }}
              </Button>
              <Button
                v-if="configView?.api_key_source === 'database'"
                variant="outline"
                :disabled="savingConfig"
                @click="saveConfig(true)"
              >
                {{ t('fateai.config.clearDbKey') }}
              </Button>
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{{ t('fateai.account.title') }}</CardTitle>
          </CardHeader>
          <CardContent>
            <div v-if="!account" class="text-sm text-muted-foreground py-6">
              {{ t('fateai.account.empty') }}
            </div>
            <div v-else class="grid grid-cols-2 gap-4 text-sm">
              <div>
                <div class="text-muted-foreground">{{ t('fateai.account.email') }}</div>
                <div class="font-medium mt-1">{{ account.email }}</div>
              </div>
              <div>
                <div class="text-muted-foreground">{{ t('fateai.account.balance') }}</div>
                <div class="text-lg font-bold mt-1">{{ formatFen(account.balanceFen) }}</div>
              </div>
              <div>
                <div class="text-muted-foreground">{{ t('fateai.account.pricingTier') }}</div>
                <div class="font-medium mt-1">{{ account.pricingTier }}</div>
              </div>
              <div>
                <div class="text-muted-foreground">{{ t('fateai.account.rateLimit') }}</div>
                <div class="font-medium mt-1">{{ account.api.rateLimitPerMin }} / min</div>
              </div>
              <div>
                <div class="text-muted-foreground">{{ t('fateai.account.spent24h') }}</div>
                <div class="font-medium mt-1">{{ formatFen(account.api.spentLast24hFen) }}</div>
              </div>
              <div>
                <div class="text-muted-foreground">{{ t('fateai.account.dailyLimit') }}</div>
                <div class="font-medium mt-1">
                  {{ account.api.dailySpendLimitFen === null ? t('fateai.account.unlimited') : formatFen(account.api.dailySpendLimitFen) }}
                </div>
              </div>
              <div class="col-span-2">
                <div class="text-muted-foreground mb-1">{{ t('fateai.account.scopes') }}</div>
                <div class="flex flex-wrap gap-1.5">
                  <Badge v-for="scope in account.api.scopes" :key="scope" variant="secondary">{{ scope }}</Badge>
                </div>
              </div>
              <div class="col-span-2">
                <div class="text-muted-foreground mb-1">{{ t('fateai.account.services') }}</div>
                <div class="flex flex-wrap gap-2">
                  <Badge :variant="account.services.shop ? 'default' : 'destructive'">
                    shop: {{ account.services.shop ? t('fateai.account.online') : t('fateai.account.offline') }}
                  </Badge>
                  <Badge :variant="account.services.wallet ? 'default' : 'destructive'">
                    wallet: {{ account.services.wallet ? t('fateai.account.online') : t('fateai.account.offline') }}
                  </Badge>
                  <Badge :variant="account.services.redeem ? 'default' : 'destructive'">
                    redeem: {{ account.services.redeem ? t('fateai.account.online') : t('fateai.account.offline') }}
                  </Badge>
                </div>
              </div>
            </div>
          </CardContent>
        </Card>
      </TabsContent>

      <TabsContent value="bindings" class="space-y-4">
        <Card>
          <CardHeader class="flex flex-row items-center justify-between">
            <CardTitle>{{ t('fateai.bindings.upstreamListTitle') }}</CardTitle>
            <Button size="sm" variant="outline" :disabled="loadingUpstream" @click="loadUpstreamProducts">
              {{ t('fateai.bindings.refreshUpstream') }}
            </Button>
          </CardHeader>
          <CardContent>
            <div v-if="upstreamProducts.length === 0" class="text-sm text-muted-foreground">
              -
            </div>
            <div v-else class="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
              <div v-for="p in upstreamProducts" :key="p.productId" class="rounded-lg border p-3 text-sm space-y-1">
                <div class="flex items-center justify-between gap-2">
                  <span class="font-semibold">{{ p.name }}</span>
                  <Badge :variant="p.available && p.stockStatus !== 'out_of_stock' ? 'default' : 'secondary'">
                    {{ p.available && p.stockStatus !== 'out_of_stock' ? t('fateai.bindings.stockIn') : t('fateai.bindings.stockOut') }}
                  </Badge>
                </div>
                <div class="font-mono text-xs text-muted-foreground">{{ p.productId }} ({{ p.type }} / {{ p.sku }})</div>
                <div class="flex items-center justify-between pt-1">
                  <span class="font-bold">{{ formatFen(p.unitPriceFen) }}</span>
                  <span class="text-xs text-muted-foreground">{{ t('fateai.bindings.maxQty') }}: {{ p.maxQty }}</span>
                </div>
              </div>
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader class="flex flex-row items-center justify-between">
            <CardTitle>{{ t('fateai.bindings.title') }}</CardTitle>
            <Button size="sm" @click="openCreateBinding">{{ t('fateai.bindings.add') }}</Button>
          </CardHeader>
          <CardContent>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{{ t('fateai.bindings.localProduct') }}</TableHead>
                  <TableHead>{{ t('fateai.bindings.fateaiProduct') }}</TableHead>
                  <TableHead>{{ t('fateai.bindings.currentPrice') }}</TableHead>
                  <TableHead>{{ t('fateai.bindings.maxPriceFen') }}</TableHead>
                  <TableHead>{{ t('fateai.bindings.autoRedeem') }}</TableHead>
                  <TableHead>{{ t('fateai.purchases.status') }}</TableHead>
                  <TableHead class="text-right">{{ t('fateai.purchases.actions') }}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                <TableRow v-if="bindings.length === 0">
                  <TableCell colspan="7" class="text-center text-muted-foreground py-8">{{ t('fateai.bindings.empty') }}</TableCell>
                </TableRow>
                <TableRow v-for="item in bindings" :key="item.id">
                  <TableCell>
                    <div class="font-medium">{{ localProductTitle(item.local_product_id) }}</div>
                    <div class="text-xs text-muted-foreground">
                      SKU: {{ item.local_sku_id ? `#${item.local_sku_id}` : t('fateai.bindings.allSkus') }}
                    </div>
                  </TableCell>
                  <TableCell>
                    <div class="font-mono text-xs">{{ item.fateai_product_id }}</div>
                    <div class="text-xs text-muted-foreground">{{ item.fateai_product_name || item.fateai_sku }}</div>
                  </TableCell>
                  <TableCell>{{ formatFen(item.last_unit_price_fen) }}</TableCell>
                  <TableCell>{{ item.max_unit_price_fen > 0 ? formatFen(item.max_unit_price_fen) : t('fateai.account.unlimited') }}</TableCell>
                  <TableCell>
                    <Badge :variant="item.auto_redeem_enabled ? 'default' : 'secondary'">
                      {{ item.auto_redeem_enabled ? t('fateai.common.on') : t('fateai.common.off') }}
                    </Badge>
                  </TableCell>
                  <TableCell>
                    <Badge :variant="item.is_active ? 'default' : 'secondary'">
                      {{ item.is_active ? t('fateai.bindings.active') : t('fateai.bindings.inactive') }}
                    </Badge>
                  </TableCell>
                  <TableCell class="text-right space-x-2">
                    <Button size="sm" variant="outline" @click="attachOptionalForm(item)">{{ t('fateai.bindings.attachForm') }}</Button>
                    <Button size="sm" variant="outline" @click="openEditBinding(item)">{{ t('fateai.bindings.edit') }}</Button>
                    <Button size="sm" variant="destructive" @click="deleteBinding(item)">{{ t('fateai.common.delete') }}</Button>
                  </TableCell>
                </TableRow>
              </TableBody>
            </Table>
          </CardContent>
        </Card>
      </TabsContent>

      <TabsContent value="purchases" class="space-y-4">
        <Card>
          <CardHeader>
            <CardTitle>{{ t('fateai.purchases.title') }}</CardTitle>
          </CardHeader>
          <CardContent class="space-y-4">
            <div class="flex flex-wrap gap-3">
              <Input v-model="purchaseFilter.order_no" class="w-64" :placeholder="t('fateai.purchases.searchOrderPlaceholder')" @keyup.enter="loadPurchases(1)" />
              <Select v-model="purchaseFilter.status" @update:model-value="() => loadPurchases(1)">
                <SelectTrigger class="w-44">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="ALL">{{ t('fateai.purchases.allStatuses') }}</SelectItem>
                  <SelectItem value="pending">{{ t('fateai.purchases.statuses.pending') }}</SelectItem>
                  <SelectItem value="purchasing">{{ t('fateai.purchases.statuses.purchasing') }}</SelectItem>
                  <SelectItem value="purchased">{{ t('fateai.purchases.statuses.purchased') }}</SelectItem>
                  <SelectItem value="failed">{{ t('fateai.purchases.statuses.failed') }}</SelectItem>
                  <SelectItem value="paused">{{ t('fateai.purchases.statuses.paused') }}</SelectItem>
                  <SelectItem value="rejected">{{ t('fateai.purchases.statuses.rejected') }}</SelectItem>
                </SelectContent>
              </Select>
              <Button variant="outline" :disabled="loadingPurchases" @click="loadPurchases(1)">{{ t('fateai.common.refresh') }}</Button>
            </div>

            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{{ t('fateai.purchases.orderNo') }}</TableHead>
                  <TableHead>{{ t('fateai.purchases.product') }}</TableHead>
                  <TableHead>{{ t('fateai.purchases.qty') }}</TableHead>
                  <TableHead>{{ t('fateai.purchases.cost') }}</TableHead>
                  <TableHead>{{ t('fateai.purchases.status') }}</TableHead>
                  <TableHead>{{ t('fateai.purchases.error') }}</TableHead>
                  <TableHead>{{ t('fateai.purchases.createdAt') }}</TableHead>
                  <TableHead class="text-right">{{ t('fateai.purchases.actions') }}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                <TableRow v-if="purchases.length === 0">
                  <TableCell colspan="8" class="text-center text-muted-foreground py-8">{{ t('fateai.purchases.empty') }}</TableCell>
                </TableRow>
                <TableRow v-for="p in purchases" :key="p.id">
                  <TableCell>
                    <div class="font-mono text-xs">{{ p.local_order_no }}</div>
                    <div v-if="p.fateai_order_no" class="font-mono text-xs text-muted-foreground">{{ p.fateai_order_no }}</div>
                  </TableCell>
                  <TableCell class="font-mono text-xs">{{ p.fateai_product_id }}</TableCell>
                  <TableCell>{{ p.quantity }}</TableCell>
                  <TableCell>{{ formatFen(p.total_fen || p.expected_unit_price_fen * p.quantity) }}</TableCell>
                  <TableCell>
                    <Badge :variant="p.status === 'purchased' ? 'default' : p.status === 'paused' || p.status === 'failed' || p.status === 'rejected' ? 'destructive' : 'secondary'">
                      {{ purchaseStatusLabel(p.status) }}
                    </Badge>
                  </TableCell>
                  <TableCell class="max-w-xs truncate text-xs text-muted-foreground" :title="p.last_error_message">
                    {{ p.last_error_code ? `${p.last_error_code}: ${p.last_error_message || ''}` : '-' }}
                  </TableCell>
                  <TableCell class="text-xs">{{ formatDate(p.created_at) }}</TableCell>
                  <TableCell class="text-right">
                    <Button
                      v-if="p.status !== 'purchased' && p.status !== 'purchasing'"
                      size="sm"
                      variant="outline"
                      :disabled="retryingPurchaseId === p.id"
                      @click="retryPurchase(p)"
                    >
                      {{ t('fateai.purchases.retry') }}
                    </Button>
                  </TableCell>
                </TableRow>
              </TableBody>
            </Table>

            <ListPagination
              :page="purchasePagination.page"
              :total-page="purchasePagination.total_page"
              :total="purchasePagination.total"
              @change-page="loadPurchases"
            />
          </CardContent>
        </Card>
      </TabsContent>

      <TabsContent value="cards" class="space-y-4">
        <Card>
          <CardHeader>
            <CardTitle>{{ t('fateai.cards.title') }}</CardTitle>
          </CardHeader>
          <CardContent class="space-y-4">
            <div class="flex flex-wrap gap-3">
              <Input v-model="cardFilter.order_no" class="w-56" :placeholder="t('fateai.cards.searchOrderPlaceholder')" @keyup.enter="loadCards(1)" />
              <Input v-model="cardFilter.card_code" class="w-56" :placeholder="t('fateai.cards.searchCardPlaceholder')" @keyup.enter="loadCards(1)" />
              <Select v-model="cardFilter.redeem_state" @update:model-value="() => loadCards(1)">
                <SelectTrigger class="w-44">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="ALL">{{ t('fateai.cards.allStates') }}</SelectItem>
                  <SelectItem value="not_submitted">{{ t('fateai.cards.states.not_submitted') }}</SelectItem>
                  <SelectItem value="queued">{{ t('fateai.cards.states.queued') }}</SelectItem>
                  <SelectItem value="processing">{{ t('fateai.cards.states.processing') }}</SelectItem>
                  <SelectItem value="succeeded">{{ t('fateai.cards.states.succeeded') }}</SelectItem>
                  <SelectItem value="failed">{{ t('fateai.cards.states.failed') }}</SelectItem>
                  <SelectItem value="rejected">{{ t('fateai.cards.states.rejected') }}</SelectItem>
                  <SelectItem value="manual_review">{{ t('fateai.cards.states.manual_review') }}</SelectItem>
                  <SelectItem value="voided">{{ t('fateai.cards.states.voided') }}</SelectItem>
                </SelectContent>
              </Select>
              <Button variant="outline" :disabled="loadingCards" @click="loadCards(1)">{{ t('fateai.common.refresh') }}</Button>
            </div>

            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{{ t('fateai.cards.orderNo') }}</TableHead>
                  <TableHead>{{ t('fateai.cards.cardCode') }}</TableHead>
                  <TableHead>{{ t('fateai.cards.state') }}</TableHead>
                  <TableHead>{{ t('fateai.cards.account') }}</TableHead>
                  <TableHead>{{ t('fateai.cards.message') }}</TableHead>
                  <TableHead>{{ t('fateai.cards.updatedAt') }}</TableHead>
                  <TableHead class="text-right">{{ t('fateai.cards.actions') }}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                <TableRow v-if="cards.length === 0">
                  <TableCell colspan="7" class="text-center text-muted-foreground py-8">{{ t('fateai.cards.empty') }}</TableCell>
                </TableRow>
                <TableRow v-for="card in cards" :key="card.id">
                  <TableCell class="font-mono text-xs">
                    <div>{{ card.local_order_no }}</div>
                    <div class="text-muted-foreground">{{ card.fateai_sku || card.fateai_product_id }}</div>
                  </TableCell>
                  <TableCell>
                    <div class="flex items-center gap-2">
                      <span class="font-mono text-xs">{{ card.card_code }}</span>
                      <Button size="sm" variant="ghost" class="h-6 px-2 text-xs" @click="copyCardCode(card.card_code)">
                        {{ t('fateai.cards.copy') }}
                      </Button>
                    </div>
                  </TableCell>
                  <TableCell>
                    <Badge :variant="card.redeem_state === 'succeeded' ? 'default' : card.redeem_state === 'failed' || card.redeem_state === 'rejected' || card.redeem_state === 'voided' ? 'destructive' : 'secondary'">
                      {{ cardStateLabel(card.redeem_state) }}
                    </Badge>
                  </TableCell>
                  <TableCell class="text-xs">{{ card.redeemed_account || card.submitted_account || '-' }}</TableCell>
                  <TableCell class="max-w-xs truncate text-xs text-muted-foreground" :title="card.redeem_message || card.last_error_message">
                    {{ card.redeem_message || card.last_error_message || '-' }}
                  </TableCell>
                  <TableCell class="text-xs">{{ formatDate(card.updated_at) }}</TableCell>
                  <TableCell class="text-right space-x-2">
                    <Button size="sm" variant="outline" :disabled="refreshingCardId === card.id" @click="refreshCard(card)">
                      {{ t('fateai.cards.refresh') }}
                    </Button>
                    <Button v-if="card.can_submit" size="sm" @click="openRedeemDialog(card)">
                      {{ t('fateai.cards.redeem') }}
                    </Button>
                  </TableCell>
                </TableRow>
              </TableBody>
            </Table>

            <ListPagination
              :page="cardPagination.page"
              :total-page="cardPagination.total_page"
              :total="cardPagination.total"
              @change-page="loadCards"
            />
          </CardContent>
        </Card>
      </TabsContent>
    </Tabs>

    <Dialog v-model:open="showBindingDialog">
      <DialogContent class="max-w-lg">
        <DialogHeader>
          <DialogTitle>{{ editingBindingId ? t('fateai.bindings.edit') : t('fateai.bindings.add') }}</DialogTitle>
        </DialogHeader>
        <div class="space-y-4">
          <div class="space-y-2">
            <Label>{{ t('fateai.bindings.localProduct') }}</Label>
            <Select v-model="bindingForm.local_product_id" @update:model-value="() => (bindingForm.local_sku_id = '0')">
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem v-for="p in localProducts" :key="p.id" :value="String(p.id)">
                  {{ getLocalizedText(p.title) || p.slug }} (#{{ p.id }})
                </SelectItem>
              </SelectContent>
            </Select>
          </div>

          <div v-if="selectedLocalProduct?.skus?.length" class="space-y-2">
            <Label>{{ t('fateai.bindings.localSku') }}</Label>
            <Select v-model="bindingForm.local_sku_id">
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="0">{{ t('fateai.bindings.allSkus') }}</SelectItem>
                <SelectItem v-for="sku in selectedLocalProduct.skus" :key="sku.id" :value="String(sku.id)">
                  {{ sku.sku_code || `#${sku.id}` }}
                </SelectItem>
              </SelectContent>
            </Select>
          </div>

          <div class="space-y-2">
            <Label>{{ t('fateai.bindings.fateaiProduct') }}</Label>
            <Select v-if="upstreamProducts.length" v-model="bindingForm.fateai_product_id">
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem v-for="up in upstreamProducts" :key="up.productId" :value="up.productId">
                  {{ up.name }} ({{ up.productId }} · {{ formatFen(up.unitPriceFen) }})
                </SelectItem>
              </SelectContent>
            </Select>
            <Input v-else v-model="bindingForm.fateai_product_id" placeholder="persona-single" />
          </div>

          <div class="space-y-2">
            <Label>{{ t('fateai.bindings.maxPriceFen') }}</Label>
            <Input v-model.number="bindingForm.max_unit_price_fen" type="number" min="0" />
          </div>

          <div class="grid grid-cols-2 gap-3">
            <div class="space-y-2">
              <Label>{{ t('fateai.bindings.accountFieldKey') }}</Label>
              <Input v-model="bindingForm.account_field_key" />
            </div>
            <div class="space-y-2">
              <Label>{{ t('fateai.bindings.linkFieldKey') }}</Label>
              <Input v-model="bindingForm.link_field_key" />
            </div>
          </div>

          <div class="flex items-center justify-between">
            <Label>{{ t('fateai.bindings.autoRedeem') }}</Label>
            <Switch :model-value="bindingForm.auto_redeem_enabled" @update:model-value="(v) => (bindingForm.auto_redeem_enabled = Boolean(v))" />
          </div>

          <div class="flex items-center justify-between">
            <Label>{{ t('fateai.bindings.attachFormOnSave') }}</Label>
            <Switch :model-value="bindingForm.attach_optional_form_field" @update:model-value="(v) => (bindingForm.attach_optional_form_field = Boolean(v))" />
          </div>

          <div class="flex items-center justify-between">
            <Label>{{ t('fateai.bindings.active') }}</Label>
            <Switch :model-value="bindingForm.is_active" @update:model-value="(v) => (bindingForm.is_active = Boolean(v))" />
          </div>

          <div class="flex justify-end gap-2 pt-2">
            <Button variant="outline" @click="showBindingDialog = false">{{ t('fateai.common.cancel') }}</Button>
            <Button :disabled="savingBinding" @click="saveBinding">{{ t('fateai.config.save') }}</Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>

    <Dialog v-model:open="showRedeemDialog">
      <DialogContent class="max-w-lg">
        <DialogHeader>
          <DialogTitle>{{ t('fateai.cards.redeemDialogTitle') }}</DialogTitle>
        </DialogHeader>
        <div class="space-y-4">
          <div v-if="redeemTargetCard" class="rounded-md bg-muted p-3 font-mono text-xs">
            {{ redeemTargetCard.card_code }}
          </div>
          <div class="space-y-2">
            <Label>{{ t('fateai.cards.accountInput') }}</Label>
            <Input v-model="redeemForm.account" :placeholder="t('fateai.cards.accountPlaceholder')" />
          </div>
          <div class="space-y-2">
            <Label>{{ t('fateai.cards.linkInput') }}</Label>
            <Textarea v-model="redeemForm.link" rows="3" :placeholder="t('fateai.cards.linkPlaceholder')" />
          </div>
          <div class="flex justify-end gap-2 pt-2">
            <Button variant="outline" @click="showRedeemDialog = false">{{ t('fateai.common.cancel') }}</Button>
            <Button :disabled="submittingRedeem" @click="submitAdminRedeem">{{ t('fateai.cards.submitRedeem') }}</Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  </div>
</template>
