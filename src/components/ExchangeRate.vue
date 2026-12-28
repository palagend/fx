<template>
  <div class="exchange-rate-container">
    <!-- 头部标题 + 刷新 -->
    <header class="page-header">
      <h1 class="page-title">
        <Icon icon="mdi:swap-horizontal" />
        <span>汇率换算</span>
      </h1>
      <button class="refresh-btn" @click="getRate(true)" :disabled="loading">
        <Icon :icon="loading ? 'mdi:loading' : 'mdi:refresh'" :class="{ spin: loading }" />
        <span>刷新</span>
      </button>
    </header>

    <!-- 单页流：输入 / 实时汇率 / 结果 / 损耗分析 同屏展示 -->
    <div class="main-card">
      <!-- 货币选择行 -->
      <div class="currency-selector">
        <div class="currency-box" @click="showFromSelector = true">
          <span class="currency-flag">{{ getCurrencyFlag(from) }}</span>
          <div class="currency-info">
            <span class="currency-code">{{ from }}</span>
            <span class="currency-name">{{ getCurrencyName(from) }}</span>
          </div>
          <Icon icon="mdi:chevron-right" class="arrow-icon" />
        </div>

        <button class="swap-btn" @click="swapCurrency" :class="{ swapping: isSwapping }">
          <Icon icon="mdi:swap-horizontal" />
        </button>

        <div class="currency-box" @click="showToSelector = true">
          <span class="currency-flag">{{ getCurrencyFlag(to) }}</span>
          <div class="currency-info">
            <span class="currency-code">{{ to }}</span>
            <span class="currency-name">{{ getCurrencyName(to) }}</span>
          </div>
          <Icon icon="mdi:chevron-right" class="arrow-icon" />
        </div>
      </div>

      <!-- 实时汇率状态区 -->
      <div class="rate-status" v-if="rateFixed">
        <div class="rate-main">
          <span class="rate-eq">1 {{ from }} =</span>
          <span class="rate-num">{{ rateFixed }}</span>
          <span class="rate-eq">{{ to }}</span>
        </div>
        <div class="rate-meta">
          <span class="source-badge" :class="{ degraded: rateDegraded }">
            {{ rateSourceLabel || '未知数据源' }}
          </span>
          <span class="rate-time" v-if="updateTime">
            <Icon icon="mdi:clock-outline" />
            报价时间 {{ updateTime }}
          </span>
        </div>
        <div class="rate-degraded-tip" v-if="rateDegraded">
          主源暂不可用，已自动降级 · 优先级：Wise → ExchangeRate.dev → ER-API
        </div>
      </div>
      <div class="rate-status loading-status" v-else-if="loading">
        <Icon icon="mdi:loading" class="spin" />
        <span>正在获取汇率…</span>
      </div>

      <!-- 金额输入区 -->
      <div class="amount-section">
        <div class="amount-input-box">
          <span class="amount-symbol">{{ getCurrencySymbol(from) }}</span>
          <input
            type="number"
            inputmode="decimal"
            v-model.number="amount"
            placeholder="0.00"
            class="amount-input"
            @input="result = ''"
          />
          <button v-if="amount" class="clear-btn" @click="clearAmount">
            <Icon icon="mdi:close-circle" />
          </button>
        </div>
        <div class="amount-hint">请输入兑换金额</div>
      </div>

      <!-- 快捷金额 -->
      <div class="quick-amounts">
        <button
          v-for="amt in quickAmounts"
          :key="amt"
          class="quick-amount-btn"
          :class="{ active: amount === amt }"
          @click="setAmount(amt)"
        >
          {{ formatCompactNumber(amt) }}
        </button>
      </div>

      </div>

    <!-- 换算结果卡片（与输入同屏，输入即算） -->
    <div class="result-section">
      <!-- 结果展示卡片 -->
      <div ref="resultCardRef" class="result-card" v-if="result" @click="copyResult">
      <div class="result-header">
        <span class="result-label">换算结果</span>
        <button class="copy-btn" :class="{ copied: copySuccess }" @click.stop="copyResult">
          <Icon :icon="copySuccess ? 'mdi:check' : 'mdi:content-copy'" />
        </button>
      </div>
      <div class="result-body">
        <div class="result-from">
          <span class="result-amount">{{ formatNumber(amount) }}</span>
          <span class="result-currency">{{ from }}</span>
        </div>
        <div class="result-equals">
          <Icon icon="mdi:arrow-down" />
        </div>
        <div class="result-to">
          <span class="result-amount highlight">{{ formatNumber(result) }}</span>
          <span class="result-currency">{{ to }}</span>
        </div>
      </div>
      <div class="result-footer" v-if="updateTime">
        <Icon icon="mdi:clock-outline" />
        <span>更新时间：{{ updateTime }}</span>
        <span class="result-source" v-if="rateSource">
          <Icon icon="mdi:database-outline" />
          <span>数据源：{{ rateSourceLabel }}</span>
        </span>
      </div>
    </div>

    <!-- 兑换损耗分析（始终展开，输入联动） -->
    <div class="loss-section" v-if="result">
      <div class="loss-fields">
        <div class="loss-field">
          <label>实际到账金额 ({{ to }})</label>
          <div class="loss-field-row">
            <span class="loss-symbol">{{ getCurrencySymbol(to) }}</span>
            <input
              type="number"
              inputmode="decimal"
              v-model.number="actualAmount"
              placeholder="0.00"
            />
          </div>
        </div>

        <div class="loss-field">
          <div class="loss-field-head">
            <label>返现金额（可选）</label>
            <div class="currency-toggle">
              <button
                v-for="m in ['from', 'to']"
                :key="m"
                class="currency-toggle-btn"
                :class="{ active: cashbackCurrencyAs === m }"
                @click="cashbackCurrencyAs = m"
              >
                {{ m === 'from' ? from : to }}
              </button>
            </div>
          </div>
          <div class="loss-field-row">
            <span class="loss-symbol">{{ getCurrencySymbol(cashbackCurrency) }}</span>
            <input
              type="number"
              inputmode="decimal"
              v-model.number="cashbackAmount"
              placeholder="0.00"
            />
          </div>
        </div>
      </div>

      <!-- 综合损益：结论层 → 计算链 → 明细层，三层递进 -->
      <div class="net-result" v-if="lossData.show" :class="['state-' + netState]">
        <!-- ① 结论层：唯一视觉焦点，先给答案 -->
        <div class="net-conclusion">
          <div class="net-conclusion-head">
            <Icon :icon="conclusionIcon" class="net-conclusion-icon" />
            <span class="net-conclusion-label">{{ conclusionTitle }}</span>
            <span v-if="lossData.cashback > 0" class="net-conclusion-tag">
              <Icon icon="mdi:cash-refund" />
              计入返现
            </span>
          </div>
          <div class="net-conclusion-value">
            <em>{{ formatNumber(Math.abs(lossData.netLoss)) }}</em>
            <span class="net-conclusion-currency">{{ to }}</span>
            <span
              class="net-conclusion-rate"
              :class="netGainStateClass"
              v-if="netState !== 'neutral'"
            >（{{ signedRate(netGainRate) }}）</span>
          </div>
          <div class="net-conclusion-base">相对理论到账 {{ formatNumber(result) }} {{ to }}</div>
        </div>

        <!-- ② 计算链层：有返现时透明展示折算过程，消除"≈ 从哪来"的疑问 -->
        <div class="net-calc" v-if="lossData.cashback > 0">
          <div class="net-calc-row">
            <span class="net-calc-label">换汇损耗</span>
            <span class="net-calc-value is-loss">−{{ formatNumber(Math.abs(lossData.currentLoss)) }} {{ to }}</span>
          </div>
          <div class="net-calc-row">
            <span class="net-calc-label">返现抵扣</span>
            <span class="net-calc-value is-cashback">
              +{{ formatNumber(lossData.cashback) }} {{ lossData.cashbackCurrency }}<template v-if="lossData.cashbackCurrency !== to"> ≈ {{ formatNumber(lossData.cashbackInTo) }} {{ to }}</template>
            </span>
          </div>
          <div class="net-calc-rule" v-if="lossData.cashbackCurrency !== to">
            <Icon icon="mdi:information-outline" />
            返现按本次实际到手汇率 {{ lossData.usedRate.toFixed(4) }} 折算
          </div>
          <div class="net-calc-divider"></div>
          <div class="net-calc-row is-total">
            <span class="net-calc-label">{{ netState === 'profit' ? '净赚合计' : '净损耗合计' }}</span>
            <span class="net-calc-value" :class="netState === 'profit' ? 'is-profit' : 'is-loss'">
              {{ formatNumber(Math.abs(lossData.netLoss)) }} {{ to }}
            </span>
          </div>
        </div>

        <!-- ③ 明细层：小字两列，带口径标签，统一"损耗"术语 -->
        <div class="net-detail">
          <div class="net-detail-row">
            <span class="net-detail-label">无返现损耗率</span>
            <span class="net-detail-value">{{ Math.abs(lossData.lossRate).toFixed(2) }}%</span>
          </div>
          <div class="net-detail-row" v-if="lossData.cashback > 0">
            <span class="net-detail-label">计入返现后净损益率</span>
            <span class="net-detail-value" :class="netGainStateClass">{{ signedRate(netGainRate) }}</span>
          </div>
          <div class="net-detail-row">
            <span class="net-detail-label">{{ lossData.cashback > 0 ? '每万元净损益' : '每万元损耗' }}</span>
            <span
              class="net-detail-value"
              :class="lossData.cashback > 0 ? netGainStateClass : ''"
            >{{ (lossData.cashback > 0 ? signedAmount(netGainPer10000) : formatNumber(Math.abs(lossData.per10000Loss))) }} {{ to }}</span>
          </div>
          <div class="net-detail-note">
            正数为净赚、负数为净损；比率相对理论到账金额计算，每万元指标相对兑换本金 {{ from }} 计算
          </div>
        </div>
      </div>

      <!-- 可选：持久化损耗详情 -->
      <div class="loss-save-box" v-if="lossData.show">
        <input
          type="text"
          class="loss-remark-input"
          v-model="lossRemark"
          maxlength="200"
          placeholder="备注（如：招行 Visa 1234，方便区分哪张卡）"
        />
        <button class="save-loss-btn" @click="saveLossRecord" :disabled="savingLoss">
          <Icon :icon="savingLoss ? 'mdi:loading' : 'mdi:content-save-outline'" />
          <span>{{ savingLoss ? '保存中…' : '保存到记录' }}</span>
        </button>
      </div>
    </div>

    </div>

    <!-- 查询记录入口组：最近查询 + 我的损耗记录，集中放置 -->
    <div class="query-entry-group">
      <button class="query-entry-btn" @click="showHistoryModal = true">
        <span class="query-entry-icon">
          <Icon icon="mdi:history" />
          <span v-if="history.length > 0" class="query-entry-badge">{{ Math.min(history.length, 6) }}</span>
        </span>
        <span class="query-entry-label">最近查询</span>
      </button>
      <button class="query-entry-btn" @click="openLossRecords">
        <span class="query-entry-icon">
          <Icon icon="mdi:clipboard-text-outline" />
        </span>
        <span class="query-entry-label">损耗记录</span>
      </button>
    </div>

    <!-- 历史记录弹窗 -->
    <div v-if="showHistoryModal" class="history-modal-overlay" @click="showHistoryModal = false">
      <div class="history-modal" @click.stop>
        <div class="history-modal-header">
          <h3>
            <Icon icon="mdi:history" />
            <span>最近查询</span>
          </h3>
          <button class="close-btn" @click="showHistoryModal = false">
            <Icon icon="mdi:close" />
          </button>
        </div>
        <div class="history-modal-body">
          <div class="history-list">
            <div
              v-for="(item, index) in history.slice(0, 6)"
              :key="index"
              class="history-item"
              @click="loadHistory(item)"
            >
              <div class="history-currency-pair">
                <span class="history-flag">{{ getCurrencyFlag(item.from) }}</span>
                <span class="history-code">{{ item.from }}</span>
                <Icon icon="mdi:arrow-right" class="history-arrow" />
                <span class="history-flag">{{ getCurrencyFlag(item.to) }}</span>
                <span class="history-code">{{ item.to }}</span>
              </div>
              <div class="history-details">
                <span class="history-amount">{{ formatNumber(item.amount) }} → {{ formatNumber(item.result) }}</span>
                <span class="history-rate">{{ item.rate }}</span>
              </div>
            </div>
          </div>
        </div>
        <div class="history-modal-footer">
          <button class="clear-history-btn" @click="clearHistory">
            <Icon icon="mdi:trash-can-outline" />
            <span>清空记录</span>
          </button>
        </div>
      </div>
    </div>

    <!-- 损耗记录弹窗（数据库持久化，底部抽屉） -->
    <Transition name="sheet">
      <div v-if="showLossRecordsModal" class="history-modal-overlay" @click="showLossRecordsModal = false">
        <div class="history-modal" @click.stop>
          <div class="sheet-handle"></div>
          <div class="history-modal-header">
            <h3>
              <Icon icon="mdi:clipboard-text-outline" />
              <span>我的损耗记录</span>
            </h3>
            <button class="close-btn" @click="showLossRecordsModal = false">
              <Icon icon="mdi:close" />
            </button>
          </div>
          <div class="history-modal-body">
            <div v-if="loadingLossRecords" class="loss-records-empty">加载中…</div>
            <div v-else-if="lossRecords.length === 0" class="loss-records-empty">暂无记录，计算损耗后可保存到此处</div>
            <div v-else class="loss-card-list">
              <div v-for="item in lossRecords" :key="item.id" class="loss-record-card">
                <!-- 第一行：币种对 + 备注 + 时间 -->
                <div class="loss-record-row1">
                  <div class="history-currency-pair">
                    <span class="history-flag">{{ getCurrencyFlag(item.from_currency) }}</span>
                    <span class="history-code">{{ item.from_currency }}</span>
                    <Icon icon="mdi:arrow-right" class="history-arrow" />
                    <span class="history-flag">{{ getCurrencyFlag(item.to_currency) }}</span>
                    <span class="history-code">{{ item.to_currency }}</span>
                  </div>
                  <span v-if="item.remark" class="loss-record-chip">
                    <Icon icon="mdi:credit-card-outline" />
                    {{ item.remark }}
                  </span>
                  <span class="loss-record-time">{{ formatRecordTime(item.created_at) }}</span>
                </div>

                <!-- 第二行：金额 + 净损耗比率徽章 -->
                <div class="loss-record-row2">
                  <div class="loss-record-amounts">
                    <span class="loss-record-amount">{{ formatNumber(item.amount) }} {{ item.from_currency }}</span>
                    <Icon icon="mdi:arrow-right" class="loss-record-arrow" />
                    <span class="loss-record-amount strong">{{ formatNumber(item.actual_amount) }} {{ item.to_currency }}</span>
                  </div>
                  <div class="loss-record-rate" :class="{ profit: item.net_loss < 0 }">
                    <em>{{ Math.abs(item.net_loss_rate).toFixed(2) }}%</em>
                    <span>{{ item.net_loss < 0 ? '净收益率' : '净损耗率' }}</span>
                  </div>
                </div>
                <div class="loss-record-net" :class="{ profit: item.net_loss < 0 }">
                  {{ item.net_loss < 0 ? '收益' : '损耗' }} {{ formatNumber(Math.abs(item.net_loss)) }} {{ item.to_currency }}
                </div>

                <!-- 第三行：返现明细 + 删除 -->
                <div class="loss-record-row3">
                  <div class="loss-record-cashback">
                    <template v-if="item.cashback > 0">
                      <span class="cashback-amount">返现 {{ formatNumber(item.cashback) }} {{ item.cashback_currency || item.to_currency }}</span>
                      <span class="rate-compare">
                        <span class="rate-chip before" :class="{ profit: item.loss_rate < 0 }">返现前 {{ Math.abs(item.loss_rate).toFixed(2) }}%</span>
                        <Icon icon="mdi:arrow-right" class="rate-compare-arrow" />
                        <span class="rate-chip after" :class="{ profit: item.net_loss < 0 }">{{ Math.abs(item.net_loss_rate).toFixed(2) }}%</span>
                      </span>
                    </template>
                    <span v-else class="rate-chip before" :class="{ profit: item.net_loss < 0 }">无返现 · {{ Math.abs(item.net_loss_rate).toFixed(2) }}%</span>
                  </div>
                  <button
                    class="loss-record-delete"
                    :class="{ confirming: pendingDeleteId === item.id }"
                    @click="confirmDeleteLoss(item.id)"
                  >
                    <Icon icon="mdi:trash-can-outline" />
                    <span>{{ pendingDeleteId === item.id ? '确认删除' : '删除' }}</span>
                  </button>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </Transition>

    <!-- 货币选择弹窗 - 源货币 -->
    <div v-if="showFromSelector" class="currency-modal-overlay" @click="showFromSelector = false">
      <div class="currency-modal" @click.stop>
        <div class="currency-modal-header">
          <h3>选择源货币</h3>
          <button class="close-btn" @click="showFromSelector = false">
            <Icon icon="mdi:close" />
          </button>
        </div>
        <div class="currency-search">
          <Icon icon="mdi:magnify" />
          <input
            type="text"
            v-model="currencySearch"
            placeholder="搜索货币名称或代码"
          />
        </div>
        <div class="currency-list">
          <div class="currency-group">
            <div class="group-title">常用货币</div>
            <div
              v-for="currency in filteredCommonCurrencies"
              :key="currency.code"
              class="currency-option"
              :class="{ active: from === currency.code }"
              @click="selectFromCurrency(currency.code)"
            >
              <span class="currency-flag">{{ currency.flag }}</span>
              <div class="currency-info">
                <span class="currency-code">{{ currency.code }}</span>
                <span class="currency-name">{{ currency.name }}</span>
              </div>
              <Icon v-if="from === currency.code" icon="mdi:check" class="check-icon" />
            </div>
          </div>
          <div class="currency-group" v-if="filteredOtherCurrencies.length">
            <div class="group-title">其他货币</div>
            <div
              v-for="currency in filteredOtherCurrencies"
              :key="currency.code"
              class="currency-option"
              :class="{ active: from === currency.code }"
              @click="selectFromCurrency(currency.code)"
            >
              <span class="currency-flag">{{ currency.flag }}</span>
              <div class="currency-info">
                <span class="currency-code">{{ currency.code }}</span>
                <span class="currency-name">{{ currency.name }}</span>
              </div>
              <Icon v-if="from === currency.code" icon="mdi:check" class="check-icon" />
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- 货币选择弹窗 - 目标货币 -->
    <div v-if="showToSelector" class="currency-modal-overlay" @click="showToSelector = false">
      <div class="currency-modal" @click.stop>
        <div class="currency-modal-header">
          <h3>选择目标货币</h3>
          <button class="close-btn" @click="showToSelector = false">
            <Icon icon="mdi:close" />
          </button>
        </div>
        <div class="currency-search">
          <Icon icon="mdi:magnify" />
          <input
            type="text"
            v-model="currencySearch"
            placeholder="搜索货币名称或代码"
          />
        </div>
        <div class="currency-list">
          <div class="currency-group">
            <div class="group-title">常用货币</div>
            <div
              v-for="currency in filteredCommonCurrencies"
              :key="currency.code"
              class="currency-option"
              :class="{ active: to === currency.code }"
              @click="selectToCurrency(currency.code)"
            >
              <span class="currency-flag">{{ currency.flag }}</span>
              <div class="currency-info">
                <span class="currency-code">{{ currency.code }}</span>
                <span class="currency-name">{{ currency.name }}</span>
              </div>
              <Icon v-if="to === currency.code" icon="mdi:check" class="check-icon" />
            </div>
          </div>
          <div class="currency-group" v-if="filteredOtherCurrencies.length">
            <div class="group-title">其他货币</div>
            <div
              v-for="currency in filteredOtherCurrencies"
              :key="currency.code"
              class="currency-option"
              :class="{ active: to === currency.code }"
              @click="selectToCurrency(currency.code)"
            >
              <span class="currency-flag">{{ currency.flag }}</span>
              <div class="currency-info">
                <span class="currency-code">{{ currency.code }}</span>
                <span class="currency-name">{{ currency.name }}</span>
              </div>
              <Icon v-if="to === currency.code" icon="mdi:check" class="check-icon" />
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Toast 提示 -->
    <div class="toast" :class="{ show: toast.show }">
      <Icon :icon="toast.icon" />
      <span>{{ toast.text }}</span>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, watch } from 'vue'
import axios from 'axios'
import { Icon } from '@iconify/vue'
import { apiClient } from '../api/axios'

// 响应式数据
const amount = ref('')
const from = ref('USD')
const to = ref('CNY')
const result = ref('')
const rateFixed = ref('')
const updateTime = ref('')
// 汇率数据来源标识（wise / exchangerate.dev / open.er-api.com）
const rateSource = ref('')
// 数据源展示名
const rateSourceLabel = computed(() => {
  switch (rateSource.value) {
    case 'wise':
      return 'Wise'
    case 'exchangerate.dev':
      return 'ExchangeRate.dev'
    case 'open.er-api.com':
      return 'ER-API'
    default:
      return rateSource.value
  }
})
const actualAmount = ref('')
const cashbackAmount = ref('')
// 返现计价货币：源货币 from 或到账货币 to 两种模式，默认源货币
const cashbackCurrencyAs = ref('from')
// 返现计价货币代码：跟随当前兑换对自动推导
const cashbackCurrency = computed(() => (cashbackCurrencyAs.value === 'to' ? to.value : from.value))
const loading = ref(false)
const copySuccess = ref(false)
const showFromSelector = ref(false)
const showToSelector = ref(false)
const showHistoryModal = ref(false)
const currencySearch = ref('')
const isSwapping = ref(false)
const resultCardRef = ref(null)
// 数据源是否已降级（非 Wise 主源即视为降级）
const rateDegraded = computed(() => !!rateSource.value && rateSource.value !== 'wise')

const lossData = ref({
  show: false,
  currentLoss: 0,
  per10000Loss: 0,
  lossRate: 0,
  cashback: 0,
  cashbackCurrency: '',
  cashbackInTo: 0,
  netLoss: 0,
  netLossRate: 0,
  usedRate: 0
})

// 综合损益语义状态：profit 净赚 / loss 净损耗 / neutral 基本无损
// 阈值 0.05%：微小数字用中性色，避免被颜色放大成"很亏/很赚"的心理暗示
const netState = computed(() => {
  const d = lossData.value
  if (!d.show) return 'loss'
  if (Math.abs(d.netLossRate) < 0.05) return 'neutral'
  return d.netLoss < 0 ? 'profit' : 'loss'
})

// 净损益视角（正=净赚、负=净损耗，均相对理论到账）
const netGainRate = computed(() => -lossData.value.netLossRate)
// 每万元净损益：到账货币计价，相对兑换本金
const netGainPer10000 = computed(() => {
  if (Number(amount.value) <= 0) return 0
  return (-lossData.value.netLoss / Number(amount.value)) * 10000
})
const netGainStateClass = computed(() =>
  netState.value === 'profit' ? 'is-profit' : netState.value === 'loss' ? 'is-loss' : ''
)
// 带正负号展示：+ 为净赚、− 为净损
const signedRate = (v) => (v > 0.005 ? '+' : v < -0.005 ? '−' : '') + Math.abs(v).toFixed(2) + '%'
const signedAmount = (v) => (v > 0.005 ? '+' : v < -0.005 ? '−' : '') + formatNumber(Math.abs(v))

const conclusionTitle = computed(() => {
  const d = lossData.value
  const scope = d.cashback > 0 ? '计入返现后' : '本次换汇'
  if (netState.value === 'neutral') return '基本无损'
  return scope + (netState.value === 'profit' ? '净赚' : '净损耗')
})

const conclusionIcon = computed(() => {
  if (netState.value === 'neutral') return 'mdi:trending-neutral'
  return netState.value === 'profit' ? 'mdi:trending-up' : 'mdi:trending-down'
})

const toast = ref({
  show: false,
  text: '',
  icon: 'mdi:check'
})

const history = ref([])

// 损耗记录持久化（数据库）
const lossRemark = ref('')
const savingLoss = ref(false)
const lossRecords = ref([])
const showLossRecordsModal = ref(false)
const loadingLossRecords = ref(false)
// 待确认删除的记录 ID（第一次点击变为“确认删除”，再次点击才真正删除）
const pendingDeleteId = ref(null)

// 货币数据
const commonCurrencies = ref([
  { code: 'USD', name: '美元', flag: '🇺🇸', symbol: '$' },
  { code: 'CNY', name: '人民币', flag: '🇨🇳', symbol: '¥' },
  { code: 'HKD', name: '港币', flag: '🇭🇰', symbol: '$' },
  { code: 'EUR', name: '欧元', flag: '🇪🇺', symbol: '€' },
  { code: 'GBP', name: '英镑', flag: '🇬🇧', symbol: '£' },
  { code: 'JPY', name: '日元', flag: '🇯🇵', symbol: '¥' }
])

const otherCurrencies = ref([
  { code: 'AUD', name: '澳元', flag: '🇦🇺', symbol: '$' },
  { code: 'CAD', name: '加元', flag: '🇨🇦', symbol: '$' },
  { code: 'CHF', name: '瑞士法郎', flag: '🇨🇭', symbol: 'Fr' },
  { code: 'SGD', name: '新加坡元', flag: '🇸🇬', symbol: '$' },
  { code: 'KRW', name: '韩元', flag: '🇰🇷', symbol: '₩' },
  { code: 'THB', name: '泰铢', flag: '🇹🇭', symbol: '฿' },
  { code: 'RUB', name: '卢布', flag: '🇷🇺', symbol: '₽' },
  { code: 'INR', name: '印度卢比', flag: '🇮🇳', symbol: '₹' },
  { code: 'MYR', name: '马来西亚林吉特', flag: '🇲🇾', symbol: 'RM' },
  { code: 'VND', name: '越南盾', flag: '🇻🇳', symbol: '₫' },
  { code: 'NZD', name: '新西兰元', flag: '🇳🇿', symbol: '$' },
  { code: 'SEK', name: '瑞典克朗', flag: '🇸🇪', symbol: 'kr' },
  { code: 'NOK', name: '挪威克朗', flag: '🇳🇴', symbol: 'kr' },
  { code: 'DKK', name: '丹麦克朗', flag: '🇩🇰', symbol: 'kr' },
  { code: 'PLN', name: '波兰兹罗提', flag: '🇵🇱', symbol: 'zł' },
  { code: 'MXN', name: '墨西哥比索', flag: '🇲🇽', symbol: '$' },
  { code: 'BRL', name: '巴西雷亚尔', flag: '🇧🇷', symbol: 'R$' },
  { code: 'ZAR', name: '南非兰特', flag: '🇿🇦', symbol: 'R' },
  { code: 'AED', name: '阿联酋迪拉姆', flag: '🇦🇪', symbol: 'د.إ' },
  { code: 'SAR', name: '沙特里亚尔', flag: '🇸🇦', symbol: '﷼' }
])

// 快捷金额
const quickAmounts = [100, 500, 1000, 5000, 10000, 50000]

// 计算属性
const allCurrencies = computed(() => [...commonCurrencies.value, ...otherCurrencies.value])

const filteredCommonCurrencies = computed(() => {
  if (!currencySearch.value) return commonCurrencies.value
  const search = currencySearch.value.toLowerCase()
  return commonCurrencies.value.filter(
    c => c.code.toLowerCase().includes(search) || c.name.includes(search)
  )
})

const filteredOtherCurrencies = computed(() => {
  if (!currencySearch.value) return otherCurrencies.value
  const search = currencySearch.value.toLowerCase()
  return otherCurrencies.value.filter(
    c => c.code.toLowerCase().includes(search) || c.name.includes(search)
  )
})

// 方法
const getCurrencyFlag = (code) => {
  const currency = allCurrencies.value.find(c => c.code === code)
  return currency?.flag || '🌍'
}

const getCurrencyName = (code) => {
  const currency = allCurrencies.value.find(c => c.code === code)
  return currency?.name || code
}

const getCurrencySymbol = (code) => {
  const currency = allCurrencies.value.find(c => c.code === code)
  return currency?.symbol || code
}

const formatNumber = (num) => {
  if (!num && num !== 0) return '0'
  return Number(num).toLocaleString('zh-CN', {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2
  })
}

const formatCompactNumber = (num) => {
  if (num >= 10000) {
    return (num / 10000).toFixed(0) + '万'
  }
  return num.toLocaleString('zh-CN')
}

const setAmount = (amt) => {
  amount.value = amt
  showToast(`已选择 ${formatCompactNumber(amt)}`, 'mdi:check')
  // 换算由 amount 侦听器自动触发
}

const clearAmount = () => {
  amount.value = ''
  result.value = ''
}

const swapCurrency = () => {
  isSwapping.value = true
  const temp = from.value
  from.value = to.value
  to.value = temp
  result.value = ''
  rateFixed.value = ''
  setTimeout(() => {
    isSwapping.value = false
  }, 300)
}

const selectFromCurrency = (code) => {
  from.value = code
  showFromSelector.value = false
  currencySearch.value = ''
  result.value = ''
  rateFixed.value = ''
}

const selectToCurrency = (code) => {
  to.value = code
  showToSelector.value = false
  currencySearch.value = ''
  result.value = ''
  rateFixed.value = ''
}

const showToast = (text, icon = 'mdi:check') => {
  toast.value = { show: true, text, icon }
  setTimeout(() => {
    toast.value.show = false
  }, 2000)
}

const getRate = async (manual = false) => {
  const hasAmount = !!amount.value && amount.value > 0
  if (manual && !hasAmount) {
    showToast('请输入有效金额', 'mdi:alert-circle')
    return
  }

  loading.value = true

  try {
    // 主接口：自有服务端代理（主源 Wise，自动降级 exchangerate.dev）
    const primaryApiUrl = '/api/exchange-rate?base=' + from.value + '&symbols=' + to.value
    // 备用接口：open.er-api.com（免费无 Key）
    const backupApiUrl = 'https://open.er-api.com/v6/latest/' + from.value

    let rate = null
    let apiTime = null

    rateSource.value = ''

    try {
      const response = await axios.get(primaryApiUrl)
      const data = response.data

      if (data && data.success && data.data) {
        rate = data.data.rate
        if (data.data.source) {
          rateSource.value = data.data.source
        }
        if (rate && data.data.timestamp) {
          apiTime = data.data.timestamp
        }
      } else if (data && !data.success) {
        console.log('Exchange rate API error:', data.error)
      }
    } catch (primaryError) {
      console.log('Primary API failed:', primaryError.message)
    }

    if (!rate) {
      try {
        const backupResponse = await axios.get(backupApiUrl)
        const backupData = backupResponse.data

        if (backupData.rates && backupData.rates[to.value]) {
          rate = backupData.rates[to.value]
          rateSource.value = 'open.er-api.com'
          apiTime = backupData.time_last_update_unix
            ? backupData.time_last_update_unix
            : null
        }
      } catch (backupError) {
        console.error('Backup API failed:', backupError.message)
      }
    }

    if (!rate) {
      showToast('获取汇率失败，请重试', 'mdi:close-circle')
      loading.value = false
      return
    }

    rateFixed.value = rate.toFixed(6)
    if (hasAmount) {
      result.value = (amount.value * rate).toFixed(2)
      saveToHistory()
    }

    const time = apiTime ? new Date(apiTime * 1000) : new Date()
    updateTime.value = time.toLocaleString('zh-CN', {
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit'
    })

    if (manual) {
      showToast('换算成功', 'mdi:check')
    }
  } catch (err) {
    showToast('网络错误，请检查连接', 'mdi:close-circle')
  } finally {
    loading.value = false
  }
}

// 静默计算损耗，返回是否计算成功（供侦听器即时重算使用）
const computeLoss = () => {
  if (!actualAmount.value || actualAmount.value <= 0 || !result.value) return false

  const currentLoss = Number(result.value) - actualAmount.value
  const lossRate = (currentLoss / Number(result.value)) * 100
  const per10000Loss = (currentLoss / Number(amount.value)) * 10000

  // 返现金额：填了即计入综合损益
  const cashback = Number(cashbackAmount.value) > 0 ? Number(cashbackAmount.value) : 0
  const cashbackCur = cashback > 0 ? cashbackCurrency.value : to.value

  // 折算为到账货币：
  // - 到账货币：直接抵扣
  // - 源货币：按本次实际使用的汇率（理论到账 / 兑换金额）折算
  let cashbackInTo = cashback
  const usedRate = Number(amount.value) > 0 ? Number(result.value) / Number(amount.value) : 0
  if (cashback > 0 && cashbackCur === from.value && Number(amount.value) > 0) {
    cashbackInTo = cashback * usedRate
  }

  const netLoss = currentLoss - cashbackInTo
  const netLossRate = (netLoss / Number(result.value)) * 100

  lossData.value = {
    show: true,
    currentLoss,
    per10000Loss,
    lossRate,
    cashback,
    cashbackCurrency: cashbackCur,
    cashbackInTo,
    netLoss,
    netLossRate,
    usedRate
  }
  return true
}

// 格式化记录时间
const formatRecordTime = (t) => {
  if (!t) return ''
  return new Date(t).toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit'
  })
}

// 保存损耗详情到数据库（可选操作）
const saveLossRecord = async () => {
  if (!lossData.value.show) {
    showToast('请先计算损耗', 'mdi:alert-circle')
    return
  }

  savingLoss.value = true
  try {
    const payload = {
      from_currency: from.value,
      to_currency: to.value,
      amount: Number(amount.value),
      theoretical_amount: Number(result.value),
      rate: Number(rateFixed.value) || (Number(amount.value) > 0 ? Number(result.value) / Number(amount.value) : 0),
      actual_amount: Number(actualAmount.value),
      current_loss: lossData.value.currentLoss,
      per_10000_loss: lossData.value.per10000Loss,
      loss_rate: lossData.value.lossRate,
      cashback: lossData.value.cashback || 0,
      cashback_currency: lossData.value.cashbackCurrency || '',
      cashback_in_to: lossData.value.cashbackInTo || 0,
      net_loss: lossData.value.netLoss,
      net_loss_rate: lossData.value.netLossRate,
      remark: (lossRemark.value || '').trim()
    }
    const response = await apiClient.post('/exchange-loss', payload)
    if (response.data?.success) {
      showToast('已保存到损耗记录', 'mdi:content-save-check-outline')
    } else {
      showToast(response.data?.error || '保存失败', 'mdi:close-circle')
    }
  } catch (err) {
    const msg = err.response?.data?.error
    if (err.response?.status === 401) {
      showToast('请先登录后再保存', 'mdi:account-alert')
    } else {
      showToast(msg || '保存失败，请稍后重试', 'mdi:close-circle')
    }
  } finally {
    savingLoss.value = false
  }
}

// 打开损耗记录弹窗并拉取列表
const openLossRecords = async () => {
  showLossRecordsModal.value = true
  loadingLossRecords.value = true
  try {
    const response = await apiClient.get('/exchange-loss?limit=100')
    lossRecords.value = response.data?.data || []
  } catch (err) {
    if (err.response?.status === 401) {
      showToast('请先登录后查看', 'mdi:account-alert')
      showLossRecordsModal.value = false
    } else {
      showToast(err.response?.data?.error || '获取记录失败', 'mdi:close-circle')
    }
    lossRecords.value = []
  } finally {
    loadingLossRecords.value = false
  }
}

// 删除一条损耗记录（需二次确认）
const confirmDeleteLoss = (id) => {
  if (pendingDeleteId.value !== id) {
    // 第一次点击：进入待确认状态，3 秒后自动取消
    pendingDeleteId.value = id
    setTimeout(() => {
      if (pendingDeleteId.value === id) {
        pendingDeleteId.value = null
      }
    }, 3000)
    return
  }
  pendingDeleteId.value = null
  deleteLossRecord(id)
}

// 删除一条损耗记录
const deleteLossRecord = async (id) => {
  try {
    const response = await apiClient.delete(`/exchange-loss?id=${id}`)
    if (response.data?.success) {
      lossRecords.value = lossRecords.value.filter(r => r.id !== id)
      showToast('记录已删除', 'mdi:trash-can-outline')
    } else {
      showToast(response.data?.error || '删除失败', 'mdi:close-circle')
    }
  } catch (err) {
    showToast(err.response?.data?.error || '删除失败', 'mdi:close-circle')
  }
}

const copyResult = () => {
  if (!result.value) return
  const text = `${amount.value} ${from.value} = ${result.value} ${to.value}`
  navigator.clipboard.writeText(text).then(() => {
    copySuccess.value = true
    showToast('已复制到剪贴板', 'mdi:content-copy')
    setTimeout(() => {
      copySuccess.value = false
    }, 2000)
  })
}

const saveToHistory = () => {
  const newItem = {
    from: from.value,
    to: to.value,
    amount: amount.value,
    result: result.value,
    rate: rateFixed.value,
    time: updateTime.value
  }

  history.value = [newItem, ...history.value.filter(
    h => !(h.from === newItem.from && h.to === newItem.to && h.amount === newItem.amount)
  )].slice(0, 6)

  localStorage.setItem('exchangeRateHistory', JSON.stringify(history.value))
}

const loadHistory = (item) => {
  from.value = item.from
  to.value = item.to
  amount.value = item.amount
  showHistoryModal.value = false
  showToast('已加载历史记录', 'mdi:history')
  // 换算由 amount / 币种侦听器自动触发
}

const clearHistory = () => {
  history.value = []
  localStorage.removeItem('exchangeRateHistory')
  showHistoryModal.value = false
  showToast('历史记录已清空', 'mdi:trash-can')
}

// 生命周期
onMounted(() => {
  const savedHistory = localStorage.getItem('exchangeRateHistory')
  if (savedHistory) {
    history.value = JSON.parse(savedHistory)
  }
  // 首屏即展示实时汇率
  getRate(false)
})

// 即时换算：金额输入 debounce 后自动换算，无需点击按钮
let convertTimer = null
const scheduleConvert = (delay = 400) => {
  if (convertTimer) clearTimeout(convertTimer)
  convertTimer = setTimeout(() => getRate(false), delay)
}

watch(amount, (val) => {
  result.value = ''
  if (val && val > 0) {
    scheduleConvert()
  }
})

// 币种变化：清空旧结果并刷新实时汇率展示
watch([from, to], () => {
  result.value = ''
  rateFixed.value = ''
  lossData.value.show = false
  if (amount.value > 0) {
    scheduleConvert(300)
  } else {
    getRate(false)
  }
})

// 损耗即时重算：到账金额 / 返现金额 / 返现开关 / 返现计价货币 变化即刷新
watch([actualAmount, cashbackAmount, cashbackCurrencyAs], () => {
  computeLoss()
})

// 换算结果变化时同步刷新损耗结果
watch(result, () => {
  computeLoss()
})
</script>

<style scoped>
/* ===== 单页流新增样式 ===== */

/* 页头：标题 + 刷新按钮 */
.page-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.refresh-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 6px 14px;
  border: 1px solid rgba(67, 97, 238, 0.25);
  border-radius: 999px;
  background: rgba(67, 97, 238, 0.08);
  color: var(--primary-color);
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
  transition: all 0.2s;
}

.refresh-btn:active {
  transform: scale(0.96);
}

.refresh-btn:disabled {
  opacity: 0.6;
  cursor: default;
}

.spin {
  animation: spin 1s linear infinite;
}

@keyframes spin {
  from { transform: rotate(0deg); }
  to { transform: rotate(360deg); }
}

/* 实时汇率状态区（扁平：无底色盒） */
.rate-status {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 2px 4px;
  margin-bottom: 16px;
}

.rate-main {
  display: flex;
  align-items: baseline;
  gap: 6px;
  flex-wrap: wrap;
}

.rate-eq {
  font-size: 14px;
  color: var(--text-secondary, #888);
}

.rate-num {
  font-size: 22px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  color: var(--primary-color);
}

.rate-meta {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.source-badge {
  padding: 2px 10px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 600;
  background: rgba(46, 125, 50, 0.12);
  color: #2e7d32;
}

.source-badge.degraded {
  background: rgba(255, 152, 0, 0.15);
  color: #e65100;
}

.rate-time {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  color: var(--text-secondary, #999);
}

.rate-degraded-tip {
  font-size: 11px;
  color: #e65100;
}

.loading-status {
  flex-direction: row;
  align-items: center;
  justify-content: center;
  gap: 8px;
  font-size: 13px;
  color: var(--text-secondary, #999);
}

/* 结果区块（与输入同屏，扁平分隔） */
.result-section {
  display: flex;
  flex-direction: column;
  margin-top: 4px;
  border-top: 1px solid var(--border-color);
  padding-top: 16px;
}

/* 综合损益压轴块：结论层 → 计算链 → 明细层（扁平：虚线分隔） */
.net-result {
  margin-top: 12px;
  padding: 12px 0 0;
  border-top: 1px dashed var(--border-color);
  --net-loss-color: #e53935;
  --net-profit-color: #2e7d32;
  --net-neutral-color: var(--text-secondary, #999);
  --net-cashback-color: #1565c0;
}

/* ① 结论层：区域唯一视觉焦点 */
.net-conclusion-head {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  font-weight: 600;
  color: var(--net-loss-color);
}

.net-result.state-profit .net-conclusion-head {
  color: var(--net-profit-color);
}

.net-result.state-neutral .net-conclusion-head {
  color: var(--net-neutral-color);
}

.net-conclusion-icon {
  font-size: 18px;
}

.net-conclusion-tag {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  font-size: 11px;
  font-weight: 500;
  padding: 1px 8px;
  border-radius: 999px;
  color: var(--net-cashback-color);
  background: rgba(21, 101, 192, 0.08);
}

.net-conclusion-value {
  display: flex;
  align-items: baseline;
  gap: 5px;
  margin-top: 4px;
}

.net-conclusion-value em {
  font-style: normal;
  font-size: 28px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  line-height: 1.2;
  color: var(--net-loss-color);
}

.net-result.state-profit .net-conclusion-value em {
  color: var(--net-profit-color);
}

.net-result.state-neutral .net-conclusion-value em {
  color: var(--net-neutral-color);
}

.net-conclusion-currency {
  font-size: 13px;
  font-weight: 600;
  color: var(--text-secondary, #888);
}

.net-conclusion-rate {
  font-size: 15px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  color: var(--net-loss-color);
}

.net-result.state-profit .net-conclusion-rate {
  color: var(--net-profit-color);
}

.net-result.state-neutral .net-conclusion-rate {
  color: var(--net-neutral-color);
}

.net-conclusion-base {
  margin-top: 2px;
  font-size: 11px;
  color: var(--text-muted, #aaa);
}

/* ② 计算链层：流水账式透明折算 */
.net-calc {
  margin-top: 12px;
  padding: 10px 12px;
  border-radius: 10px;
  background: var(--bg-secondary, rgba(0, 0, 0, 0.02));
}

.net-calc-row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
  font-size: 13px;
}

.net-calc-row + .net-calc-row {
  margin-top: 6px;
}

.net-calc-label {
  color: var(--text-secondary, #888);
  flex-shrink: 0;
}

.net-calc-value {
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  text-align: right;
}

.net-calc-value.is-loss {
  color: var(--net-loss-color);
}

.net-calc-value.is-profit {
  color: var(--net-profit-color);
}

.net-calc-value.is-cashback {
  color: var(--net-cashback-color);
}

.net-calc-rule {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-top: 4px;
  font-size: 11px;
  color: var(--text-muted, #aaa);
}

.net-calc-rule svg {
  font-size: 13px;
  flex-shrink: 0;
}

.net-calc-divider {
  margin: 8px 0;
  border-top: 1px dashed var(--border-color);
}

.net-calc-row.is-total .net-calc-label {
  color: var(--text-primary);
  font-weight: 600;
}

.net-calc-row.is-total .net-calc-value {
  font-size: 15px;
}

/* ③ 明细层：小字带口径标签 */
.net-detail {
  margin-top: 12px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.net-detail-row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
  font-size: 12px;
}

.net-detail-label {
  color: var(--text-secondary, #888);
}

.net-detail-value {
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  color: var(--text-primary);
}

.net-detail-value.is-loss,
.net-conclusion-rate.is-loss {
  color: var(--net-loss-color);
}

.net-detail-value.is-profit,
.net-conclusion-rate.is-profit {
  color: var(--net-profit-color);
}

.net-detail-note {
  margin-top: 4px;
  font-size: 11px;
  line-height: 1.5;
  color: var(--text-muted, #aaa);
}

/* 损耗分析区（扁平：无卡片，始终展开） */
.loss-section {
  border-top: 1px solid var(--border-color);
  padding-top: 14px;
  margin-top: 14px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.section-title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 15px;
  font-weight: 600;
  color: var(--text-primary);
}

.section-title svg {
  width: 20px;
  height: 20px;
  color: var(--primary-color);
}

.loss-fields {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.loss-field {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.loss-field label {
  font-size: 12px;
  color: var(--text-secondary);
}

.loss-field-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
}

.loss-field-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 2px;
  border-bottom: 1px solid var(--border-color);
}

.loss-field-row:focus-within {
  border-bottom-color: var(--primary-color);
}

.loss-field-row input {
  flex: 1;
  min-width: 0;
  border: none;
  background: transparent;
  font-size: 20px;
  font-weight: 600;
  color: var(--text-primary);
  outline: none;
}

.loss-field-row input::placeholder {
  color: var(--text-muted);
  font-weight: 400;
}

.exchange-rate-container {
  max-width: 480px;
  margin: 0 auto;
  padding: 16px;
  padding-bottom: 100px;
}

/* 卡片切换过渡 */
.card-switch-enter-active,
.card-switch-leave-active {
  transition: transform 0.3s ease, opacity 0.3s ease;
}

.card-switch-enter-from {
  transform: translateX(32px);
  opacity: 0;
}

.card-switch-leave-to {
  transform: translateX(-32px);
  opacity: 0;
}

.result-view {
  display: flex;
  flex-direction: column;
}

/* 返回修改按钮 */
.back-to-edit-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 12px;
  margin-top: 4px;
  border: none;
  border-radius: 12px;
  background: rgba(67, 97, 238, 0.08);
  color: var(--primary-color);
  font-size: 14px;
  font-weight: 600;
  cursor: pointer;
  transition: all 0.2s;
}

.back-to-edit-btn:active {
  transform: scale(0.98);
}

/* 页面头部 */
.page-header {
  text-align: center;
  margin-bottom: 20px;
  padding-top: 8px;
}

.page-title {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  font-size: 22px;
  font-weight: 700;
  color: var(--text-primary);
  margin: 0 0 6px 0;
}

.page-title svg {
  width: 28px;
  height: 28px;
  color: var(--primary-color);
}

.page-subtitle {
  font-size: 13px;
  color: var(--text-secondary);
  margin: 0;
}

/* 主卡片 */
.main-card {
  background: transparent;
  border-radius: 0;
  padding: 0;
  box-shadow: none;
  border: none;
  margin-bottom: 8px;
}

/* 货币选择器 */
.currency-selector {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
}

.currency-box {
  flex: 1;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 2px;
  background: transparent;
  border-radius: 0;
  cursor: pointer;
  transition: border-color 0.2s;
  border: none;
  border-bottom: 1px solid var(--border-color);
}

.currency-box:hover {
  border-bottom-color: var(--primary-color);
  background: transparent;
}

.currency-flag {
  font-size: 28px;
  line-height: 1;
}

.currency-info {
  display: flex;
  flex-direction: column;
  flex: 1;
}

.currency-code {
  font-size: 18px;
  font-weight: 700;
  color: var(--text-primary);
  line-height: 1.2;
}

.currency-name {
  font-size: 12px;
  color: var(--text-secondary);
  line-height: 1.2;
}

.arrow-icon {
  width: 20px;
  height: 20px;
  color: var(--text-muted);
}

.swap-btn {
  width: 44px;
  height: 44px;
  border-radius: 50%;
  border: none;
  background: linear-gradient(135deg, var(--primary-color), var(--primary-dark));
  color: white;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition: all 0.3s;
  flex-shrink: 0;
}

.swap-btn:hover {
  transform: scale(1.1);
  box-shadow: 0 4px 12px rgba(67, 97, 238, 0.4);
}

.swap-btn.swapping {
  transform: rotate(180deg);
}

.swap-btn svg {
  width: 24px;
  height: 24px;
}

/* 汇率信息条 */
.rate-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 14px;
  background: linear-gradient(135deg, rgba(67, 97, 238, 0.08), rgba(67, 97, 238, 0.03));
  border-radius: 10px;
  margin-bottom: 16px;
}

.rate-label {
  font-size: 11px;
  color: var(--text-secondary);
}

.rate-value {
  font-size: 14px;
  font-weight: 600;
  color: var(--primary-color);
}

.rate-source {
  font-size: 11px;
  color: var(--text-secondary);
  padding: 2px 8px;
  border-radius: 999px;
  background: rgba(67, 97, 238, 0.08);
}

/* 金额输入区 */
.amount-section {
  margin-bottom: 16px;
}

.amount-input-box {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 2px;
  background: transparent;
  border-radius: 0;
  border: none;
  border-bottom: 2px solid var(--border-color);
  transition: border-color 0.2s;
}

.amount-input-box:focus-within {
  border-bottom-color: var(--primary-color);
}

.amount-symbol {
  font-size: 24px;
  font-weight: 600;
  color: var(--text-secondary);
}

.amount-input {
  flex: 1;
  border: none;
  background: transparent;
  font-size: 32px;
  font-weight: 700;
  color: var(--text-primary);
  outline: none;
  width: 100%;
}

.amount-input::placeholder {
  color: var(--text-muted);
}

.clear-btn {
  background: none;
  border: none;
  color: var(--text-muted);
  cursor: pointer;
  padding: 4px;
  display: flex;
  align-items: center;
  justify-content: center;
}

.clear-btn:hover {
  color: var(--text-secondary);
}

.clear-btn svg {
  width: 20px;
  height: 20px;
}

.amount-hint {
  font-size: 12px;
  color: var(--text-secondary);
  margin-top: 6px;
  padding-left: 4px;
}

/* 快捷金额 */
.quick-amounts {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  margin-bottom: 16px;
}

.quick-amount-btn {
  flex: 1;
  min-width: 48px;
  padding: 6px 8px;
  border: none;
  border-radius: 0;
  background: transparent;
  color: var(--text-secondary);
  font-size: 13px;
  font-weight: 500;
  cursor: pointer;
  transition: color 0.2s;
}

.quick-amount-btn:hover {
  color: var(--primary-color);
}

.quick-amount-btn.active {
  background: transparent;
  color: var(--primary-color);
  border-color: transparent;
  font-weight: 700;
  text-decoration: underline;
}

/* 换算按钮 */
.convert-btn {
  width: 100%;
  padding: 16px;
  border: none;
  border-radius: 14px;
  background: linear-gradient(135deg, var(--primary-color), var(--primary-dark));
  color: white;
  font-size: 16px;
  font-weight: 600;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  transition: all 0.2s;
}

.convert-btn:hover:not(:disabled) {
  transform: translateY(-2px);
  box-shadow: 0 8px 20px rgba(67, 97, 238, 0.4);
}

.convert-btn:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.convert-btn svg {
  width: 20px;
  height: 20px;
}

/* 结果卡片（扁平：无底色，仅排版） */
.result-card {
  background: transparent;
  border-radius: 0;
  padding: 0 0 16px;
  color: var(--text-primary);
  margin-bottom: 0;
  cursor: pointer;
  transition: none;
}

.result-card:hover {
  transform: none;
  box-shadow: none;
}

.result-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;
}

.result-label {
  font-size: 13px;
  color: var(--text-secondary);
}

.copy-btn {
  background: var(--bg-secondary);
  border: 1px solid var(--border-color);
  color: var(--text-secondary);
  width: 36px;
  height: 36px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition: all 0.2s;
}

.copy-btn:hover {
  border-color: var(--primary-color);
  color: var(--primary-color);
}

.copy-btn.copied {
  background: #4caf50;
  border-color: #4caf50;
  color: white;
}

.copy-btn svg {
  width: 18px;
  height: 18px;
}

.result-body {
  text-align: center;
}

.result-from,
.result-to {
  display: flex;
  align-items: baseline;
  justify-content: center;
  gap: 8px;
}

.result-amount {
  font-size: 22px;
  font-weight: 500;
  color: var(--text-secondary);
}

.result-amount.highlight {
  font-size: 36px;
  font-weight: 700;
  color: var(--primary-color);
  font-variant-numeric: tabular-nums;
}

.result-currency {
  font-size: 15px;
  color: var(--text-secondary);
}

.result-equals {
  margin: 10px 0;
  color: var(--text-muted);
  opacity: 1;
}

.result-equals svg {
  width: 24px;
  height: 24px;
}

.result-footer {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  margin-top: 12px;
  padding-top: 12px;
  border-top: 1px solid var(--border-color);
  font-size: 12px;
  color: var(--text-secondary);
}

.result-footer svg {
  width: 14px;
  height: 14px;
}

.result-source {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  margin-left: 12px;
  padding-left: 12px;
  border-left: 1px solid var(--border-color);
}

/* 损耗保存区 */
.loss-save-box {
  margin-top: 14px;
  padding-top: 12px;
  border-top: 1px dashed rgba(0, 0, 0, 0.08);
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.loss-remark-input {
  width: 100%;
  padding: 9px 12px;
  border: 1px solid rgba(0, 0, 0, 0.1);
  border-radius: 8px;
  font-size: 13px;
  background: rgba(255, 255, 255, 0.6);
  transition: border-color 0.2s;
}

.loss-remark-input:focus {
  outline: none;
  border-color: #4299e1;
  background: #fff;
}

.loss-save-actions {
  display: flex;
  gap: 10px;
}

.save-loss-btn {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 9px 12px;
  border: none;
  border-radius: 8px;
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
  transition: all 0.2s;
  background: #4299e1;
  color: #fff;
}

.save-loss-btn:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.save-loss-btn:not(:disabled):hover {
  transform: translateY(-1px);
  box-shadow: 0 4px 10px rgba(66, 153, 225, 0.25);
}

/* 损耗记录列表（卡片式） */
.loss-records-empty {
  text-align: center;
  padding: 24px 0;
  color: #999;
  font-size: 13px;
}

.loss-card-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.loss-record-card {
  padding: 12px 14px;
  background: var(--bg-secondary);
  border-radius: 14px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

/* 第一行：币种对 + 备注 + 时间 */
.loss-record-row1 {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.loss-record-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 8px;
  border-radius: 999px;
  background: rgba(128, 90, 213, 0.1);
  color: #805ad5;
  font-size: 12px;
  font-weight: 500;
  max-width: 45%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.loss-record-chip svg {
  width: 13px;
  height: 13px;
  flex-shrink: 0;
}

.loss-record-time {
  margin-left: auto;
  font-size: 11px;
  color: #aaa;
  white-space: nowrap;
}

/* 第二行：金额 + 净损耗 */
.loss-record-row2 {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.loss-record-amounts {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--text-primary);
}

.loss-record-amount.strong {
  color: var(--primary-color);
}

.loss-record-arrow {
  width: 14px;
  height: 14px;
  color: var(--text-muted);
  flex-shrink: 0;
}

/* 净损耗比率徽章（突出展示） */
.loss-record-rate {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 1px;
  padding: 4px 10px;
  border-radius: 10px;
  background: rgba(229, 62, 62, 0.08);
  white-space: nowrap;
  flex-shrink: 0;
}

.loss-record-rate em {
  font-style: normal;
  font-size: 20px;
  font-weight: 800;
  line-height: 1.1;
  letter-spacing: -0.02em;
  color: #e53e3e;
  font-variant-numeric: tabular-nums;
}

.loss-record-rate span {
  font-size: 10px;
  font-weight: 500;
  color: var(--text-muted);
}

.loss-record-rate.profit {
  background: rgba(56, 161, 105, 0.1);
}

.loss-record-rate.profit em {
  color: #38a169;
}

.loss-record-rate.profit span {
  color: rgba(56, 161, 105, 0.75);
}

.loss-record-net {
  font-size: 12px;
  font-weight: 600;
  color: var(--text-secondary);
}

.loss-record-net.profit {
  color: #38a169;
}

/* 第三行：返现明细 + 删除 */
.loss-record-row3 {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.loss-record-cashback {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex-wrap: wrap;
}

.cashback-amount {
  font-size: 11px;
  color: #a0aec0;
  white-space: nowrap;
}

/* 返现前后比率对比 */
.rate-compare {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  white-space: nowrap;
}

.rate-chip {
  display: inline-flex;
  align-items: center;
  padding: 1px 7px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.rate-chip.before {
  color: var(--text-secondary);
  background: rgba(160, 174, 192, 0.15);
}

.rate-chip.before.profit {
  color: rgba(56, 161, 105, 0.7);
  background: rgba(56, 161, 105, 0.08);
}

.rate-chip.after {
  color: #e53e3e;
  background: rgba(229, 62, 62, 0.1);
}

.rate-chip.after.profit {
  color: #38a169;
  background: rgba(56, 161, 105, 0.12);
}

.rate-compare-arrow {
  width: 12px;
  height: 12px;
  color: var(--text-muted);
  flex-shrink: 0;
}

.loss-record-delete {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  border: none;
  background: none;
  color: #ccc;
  font-size: 12px;
  cursor: pointer;
  padding: 6px 10px;
  border-radius: 8px;
  -webkit-tap-highlight-color: transparent;
  transition: all 0.2s;
}

.loss-record-delete svg {
  width: 15px;
  height: 15px;
}

.loss-record-delete:active {
  transform: scale(0.96);
}

.loss-record-delete.confirming {
  color: #e53e3e;
  background: rgba(229, 62, 62, 0.1);
  font-weight: 600;
}

/* 底部抽屉过渡 */
.sheet-enter-active,
.sheet-leave-active {
  transition: opacity 0.25s ease;
}

.sheet-enter-active .history-modal,
.sheet-leave-active .history-modal {
  transition: transform 0.3s ease;
}

.sheet-enter-from,
.sheet-leave-to {
  opacity: 0;
}

.sheet-enter-from .history-modal,
.sheet-leave-to .history-modal {
  transform: translateY(100%);
}

.sheet-handle {
  width: 36px;
  height: 4px;
  border-radius: 999px;
  background: var(--border-color);
  margin: 10px auto 0;
}

/* 损耗卡片 */
.loss-card {
  background: transparent;
  border-radius: 0;
  padding: 14px 0 0;
  box-shadow: none;
  border: none;
  border-top: 1px solid var(--border-color);
  margin-bottom: 8px;
}

.loss-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  cursor: pointer;
  padding: 4px 0;
}

.loss-title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 15px;
  font-weight: 600;
  color: var(--text-primary);
}

.loss-title svg {
  width: 20px;
  height: 20px;
  color: var(--primary-color);
}

.toggle-icon {
  width: 20px;
  height: 20px;
  color: var(--text-muted);
  transition: transform 0.2s;
}

.loss-body {
  padding-top: 16px;
}

.loss-input-box {
  margin-bottom: 12px;
}

.loss-input-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 8px;
}

.loss-input-header label {
  margin-bottom: 0;
}

.currency-toggle {
  display: flex;
  gap: 4px;
  padding: 3px;
  background: var(--input-bg, #f5f5f5);
  border-radius: 8px;
  border: 1px solid var(--border-color, #e0e0e0);
}

.currency-toggle-btn {
  padding: 4px 12px;
  font-size: 12px;
  font-weight: 600;
  color: var(--text-secondary);
  background: transparent;
  border: none;
  border-radius: 6px;
  cursor: pointer;
  transition: all 0.2s;
}

.currency-toggle-btn.active {
  background: var(--primary-color, #1a73e8);
  color: #fff;
}

.loss-item-sub {
  display: block;
  font-size: 11px;
  color: var(--text-secondary);
  margin-top: 2px;
}

.loss-input-box label {
  display: block;
  font-size: 13px;
  color: var(--text-secondary);
  margin-bottom: 8px;
}

.loss-input-wrapper {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 14px;
  background: var(--input-bg);
  border-radius: 12px;
  border: 1px solid var(--border-color);
}

.loss-symbol {
  font-size: 18px;
  color: var(--text-secondary);
}

.loss-input-wrapper input {
  flex: 1;
  border: none;
  background: transparent;
  font-size: 18px;
  font-weight: 600;
  color: var(--text-primary);
  outline: none;
}

.calc-loss-btn {
  width: 100%;
  padding: 12px;
  border: 1px solid var(--primary-color);
  border-radius: 12px;
  background: transparent;
  color: var(--primary-color);
  font-size: 14px;
  font-weight: 600;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  margin-bottom: 16px;
  transition: all 0.2s;
}

.calc-loss-btn:hover:not(:disabled) {
  background: var(--primary-color);
  color: white;
}

.calc-loss-btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.calc-loss-btn svg {
  width: 18px;
  height: 18px;
}

.loss-result {
  background: var(--bg-secondary);
  border-radius: 14px;
  padding: 16px;
}

.loss-grid {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 12px;
}

.loss-grid-cashback {
  margin-top: 12px;
  padding-top: 12px;
  border-top: 1px dashed var(--border-color, #e0e0e0);
}

.loss-item {
  text-align: center;
}

.loss-item-label {
  display: block;
  font-size: 12px;
  color: var(--text-secondary);
  margin-bottom: 6px;
}

.loss-item-value {
  display: block;
  font-size: 15px;
  font-weight: 600;
  color: var(--text-primary);
}

.loss-item.highlight .loss-item-value {
  color: #f44336;
  font-size: 18px;
}

.loss-item.highlight.profit .loss-item-value {
  color: #4caf50;
}

/* 历史记录卡片 */
.history-card {
  background: var(--card-bg);
  border-radius: 20px;
  padding: 16px 20px;
  box-shadow: var(--shadow);
  border: 1px solid var(--border-color);
}

.history-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;
}

.history-title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 15px;
  font-weight: 600;
  color: var(--text-primary);
}

.history-title svg {
  width: 20px;
  height: 20px;
  color: var(--primary-color);
}

.clear-history-btn {
  background: none;
  border: none;
  color: var(--text-muted);
  cursor: pointer;
  padding: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 50%;
  transition: all 0.2s;
}

.clear-history-btn:hover {
  background: var(--bg-secondary);
  color: var(--text-secondary);
}

.clear-history-btn svg {
  width: 18px;
  height: 18px;
}

.history-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.history-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px;
  background: var(--bg-secondary);
  border-radius: 12px;
  cursor: pointer;
  transition: all 0.2s;
}

.history-item:hover {
  background: var(--input-bg);
}

.history-currency-pair {
  display: flex;
  align-items: center;
  gap: 6px;
}

.history-flag {
  font-size: 18px;
}

.history-code {
  font-size: 13px;
  font-weight: 600;
  color: var(--text-primary);
}

.history-arrow {
  width: 16px;
  height: 16px;
  color: var(--text-muted);
}

.history-details {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
}

.history-amount {
  font-size: 13px;
  font-weight: 600;
  color: var(--text-primary);
}

.history-rate {
  font-size: 11px;
  color: var(--text-secondary);
}

/* 查询记录入口组：最近查询 + 我的损耗记录 */
.query-entry-group {
  display: flex;
  gap: 12px;
  margin-top: 16px;
}

.query-entry-btn {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  padding: 14px 12px;
  border: none;
  border-radius: 12px;
  background: var(--bg-secondary, #f5f7fb);
  color: var(--text-primary, #333);
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
  transition: all 0.25s ease;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.06);
}

.query-entry-btn:hover {
  transform: translateY(-2px);
  box-shadow: 0 6px 14px rgba(67, 97, 238, 0.18);
  color: var(--primary-color, #4361ee);
}

.query-entry-icon {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
}

.query-entry-icon svg {
  width: 24px;
  height: 24px;
}

.query-entry-badge {
  position: absolute;
  top: -6px;
  right: -10px;
  min-width: 18px;
  height: 18px;
  padding: 0 5px;
  background: #f44336;
  color: white;
  font-size: 11px;
  font-weight: 600;
  border-radius: 9px;
  display: flex;
  align-items: center;
  justify-content: center;
}

/* 历史记录弹窗 */
.history-modal-overlay {
  position: fixed;
  top: 0;
  left: 0;
  right: 0;
  bottom: 0;
  background: rgba(0, 0, 0, 0.5);
  z-index: 1000;
  display: flex;
  align-items: flex-end;
  justify-content: center;
  backdrop-filter: blur(4px);
}

.history-modal {
  background: var(--card-bg);
  width: 100%;
  max-width: 480px;
  max-height: 70vh;
  border-radius: 20px 20px 0 0;
  display: flex;
  flex-direction: column;
  animation: slideUp 0.3s ease;
}

.history-modal-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px 20px;
  border-bottom: 1px solid var(--border-color);
}

.history-modal-header h3 {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 17px;
  font-weight: 600;
  color: var(--text-primary);
  margin: 0;
}

.history-modal-header h3 svg {
  width: 20px;
  height: 20px;
  color: var(--primary-color);
}

.history-modal-body {
  flex: 1;
  overflow-y: auto;
  padding: 12px 16px;
}

.history-modal-body .history-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.history-modal-body .history-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 16px;
  background: var(--bg-secondary);
  border-radius: 12px;
  cursor: pointer;
  transition: all 0.2s;
}

.history-modal-body .history-item:hover {
  background: var(--input-bg);
  transform: translateX(4px);
}

.history-modal-footer {
  padding: 12px 16px 20px;
  border-top: 1px solid var(--border-color);
}

.history-modal-footer .clear-history-btn {
  width: 100%;
  padding: 12px;
  border: 1px solid var(--border-color);
  border-radius: 10px;
  background: transparent;
  color: var(--text-secondary);
  font-size: 14px;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  transition: all 0.2s;
}

.history-modal-footer .clear-history-btn:hover {
  background: rgba(244, 67, 54, 0.1);
  color: #f44336;
  border-color: #f44336;
}

.history-modal-footer .clear-history-btn svg {
  width: 18px;
  height: 18px;
}

/* 货币选择弹窗 */
.currency-modal-overlay {
  position: fixed;
  top: 0;
  left: 0;
  right: 0;
  bottom: 0;
  background: rgba(0, 0, 0, 0.5);
  z-index: 1000;
  display: flex;
  align-items: flex-end;
  justify-content: center;
  backdrop-filter: blur(4px);
}

.currency-modal {
  background: var(--card-bg);
  width: 100%;
  max-width: 480px;
  max-height: 80vh;
  border-radius: 20px 20px 0 0;
  display: flex;
  flex-direction: column;
  animation: slideUp 0.3s ease;
}

@keyframes slideUp {
  from {
    transform: translateY(100%);
  }
  to {
    transform: translateY(0);
  }
}

.currency-modal-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px 20px;
  border-bottom: 1px solid var(--border-color);
}

.currency-modal-header h3 {
  font-size: 17px;
  font-weight: 600;
  color: var(--text-primary);
  margin: 0;
}

.close-btn {
  background: none;
  border: none;
  color: var(--text-muted);
  cursor: pointer;
  padding: 8px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 50%;
}

.close-btn:hover {
  background: var(--bg-secondary);
}

.close-btn svg {
  width: 20px;
  height: 20px;
}

.currency-search {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px 16px;
  margin: 12px 16px;
  background: var(--input-bg);
  border-radius: 12px;
  border: 1px solid var(--border-color);
}

.currency-search svg {
  width: 20px;
  height: 20px;
  color: var(--text-muted);
}

.currency-search input {
  flex: 1;
  border: none;
  background: transparent;
  font-size: 15px;
  color: var(--text-primary);
  outline: none;
}

.currency-search input::placeholder {
  color: var(--text-muted);
}

.currency-list {
  flex: 1;
  overflow-y: auto;
  padding: 0 16px 20px;
}

.currency-group {
  margin-bottom: 16px;
}

.group-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--text-secondary);
  padding: 8px 4px;
  margin-bottom: 4px;
}

.currency-option {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px;
  border-radius: 12px;
  cursor: pointer;
  transition: all 0.2s;
}

.currency-option:hover {
  background: var(--bg-secondary);
}

.currency-option.active {
  background: rgba(67, 97, 238, 0.1);
}

.currency-option .currency-flag {
  font-size: 24px;
}

.currency-option .currency-info {
  flex: 1;
}

.currency-option .currency-code {
  font-size: 15px;
}

.currency-option .currency-name {
  font-size: 13px;
}

.check-icon {
  width: 20px;
  height: 20px;
  color: var(--primary-color);
}

/* Toast */
.toast {
  position: fixed;
  bottom: 100px;
  left: 50%;
  transform: translateX(-50%) translateY(100px);
  background: rgba(0, 0, 0, 0.8);
  color: white;
  padding: 12px 24px;
  border-radius: 24px;
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 14px;
  opacity: 0;
  transition: all 0.3s;
  z-index: 2000;
  pointer-events: none;
}

.toast.show {
  transform: translateX(-50%) translateY(0);
  opacity: 1;
}

.toast svg {
  width: 18px;
  height: 18px;
}

/* 动画 */
.slide-enter-active,
.slide-leave-active {
  transition: all 0.3s ease;
  max-height: 400px;
  opacity: 1;
}

.slide-enter-from,
.slide-leave-to {
  max-height: 0;
  opacity: 0;
  overflow: hidden;
}

/* 深色模式适配 */
.dark .result-card {
  background: transparent;
}

.dark .rate-bar {
  background: linear-gradient(135deg, rgba(90, 123, 247, 0.15), rgba(90, 123, 247, 0.05));
}

/* 响应式 */
@media (max-width: 480px) {
  .exchange-rate-container {
    padding: 12px;
    padding-bottom: 90px;
  }

  .page-title {
    font-size: 20px;
  }

  .history-card {
    padding: 16px;
    border-radius: 16px;
  }

  .currency-flag {
    font-size: 24px;
  }

  .currency-code {
    font-size: 16px;
  }

  .amount-input {
    font-size: 28px;
  }

  .result-amount.highlight {
    font-size: 28px;
  }

  .quick-amount-btn {
    padding: 8px 6px;
    font-size: 12px;
  }

  .loss-grid {
    grid-template-columns: 1fr;
    gap: 8px;
  }

  .loss-item {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }
}
</style>
