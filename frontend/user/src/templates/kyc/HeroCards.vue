<template>
  <div class="deck" aria-hidden="true">
    <div class="book">
      <span>{{ t('kyc.art.identity') }}</span>
      <Globe2 :stroke-width="1" />
      <BadgeCheck :stroke-width="1.5" />
    </div>
    <div class="pass ivory">
      <span>{{ t('kyc.art.portal') }}</span><Building2 />
      <i></i><b>{{ t('kyc.art.org') }}</b>
    </div>
    <div class="pass orange">
      <i></i><span>{{ t('kyc.art.persona') }}</span>
      <b>{{ t('kyc.art.serial') }}</b><Asterisk />
    </div>
  </div>
</template>

<script setup lang="ts">
import { Asterisk, BadgeCheck, Building2, Globe2 } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
const { t } = useI18n()
</script>

<style scoped>
.deck {
  position: relative;
  width: min(100%, 495px);
  aspect-ratio: 2 / 1;
  container-type: inline-size;
  justify-self: end;
  pointer-events: none;
  user-select: none;
}
.pass, .book {
  position: absolute;
  font: 600 2.3cqw/1 ui-monospace, monospace;
  letter-spacing: .12em;
  border-radius: 2.5cqw;
  box-shadow: inset 0 1px 2px #ffffff8c, inset 0 -1px 2px #43200a30, 0 4cqw 6cqw -3cqw #672d145c, 0 1.3cqw 2cqw -1cqw #4b281925;
}
.book {
  right: 4%;
  top: 7%;
  width: 29%;
  height: 78%;
  transform: rotate(10deg);
  display: grid;
  place-items: center;
  padding-block: 3cqw;
  color: #e3c285;
  background: linear-gradient(105deg, #35497a, #122140 85%);
  border-left: 1.4cqw solid #1b2d50;
}
.book::after {
  content: "";
  position: absolute;
  right: 4cqw;
  top: -.4cqw;
  width: 2.5cqw;
  height: 5.5cqw;
  background: #e97d52;
  clip-path: polygon(0 0,100% 0,100% 100%,50% 78%,0 100%);
}
.book svg:first-of-type { width: 12cqw; height: 12cqw; }
.book svg:last-of-type { width: 4cqw; height: 4cqw; }
.pass {
  display: grid;
  grid-template-columns: 1fr auto;
  justify-items: start;
  align-items: center;
  align-content: space-between;
  width: 52%;
  aspect-ratio: 1.61;
  padding: 4cqw;
}
.pass svg { width: 4.5cqw; height: 4.5cqw; }
.pass i {
  width: 6.5cqw;
  height: 5cqw;
  border-radius: 1cqw;
  background:
    linear-gradient(90deg,transparent 30%,#87551755 31%, transparent 34% 66%, #87551755 67%, transparent 70%),
    linear-gradient(transparent 46%,#87551755 49%, transparent 53%),
    linear-gradient(125deg,#fff2a8, #c99846 89%);
}
.ivory {
  left: 24%;
  top: 7%;
  color: #92412a;
  background: linear-gradient(120deg, #fffefa, #f3e8d7);
  border: 1px solid #e2cdb8;
  transform: rotate(-1deg);
}
.orange {
  bottom: 7%;
  left: 2%;
  color: #fff8ee;
  background: radial-gradient(ellipse at left top, #ffb99085, transparent 58%), linear-gradient(126deg,#dd7850,#b94826);
  transform: rotate(-6deg);
}
</style>
