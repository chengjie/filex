<script setup lang="ts">
import { ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { UsersApi } from '@/api/users';
import { extractError } from '@/api/client';
import Input from '@/components/ui/Input.vue';
import Button from '@/components/ui/Button.vue';
const props=defineProps<{userId:number}>();
const emit=defineEmits<{changed:[]}>();
const {t}=useI18n();
const issuer=ref('');
const subject=ref('');
const busy=ref(false);
const error=ref('');
async function bind(){
 busy.value=true;error.value='';
 try {await UsersApi.bindIdentity(props.userId,{issuer:issuer.value.trim(),subject:subject.value.trim()});emit('changed');}
 catch(e){error.value=extractError(e,t('users.identity.failed'));}
 finally{busy.value=false;}
}
</script>
<template>
 <form class="card card-body space-y-3" data-testid="external-identity-bind" @submit.prevent="bind">
  <h2 class="font-semibold">{{t('users.identity.title')}}</h2>
  <p>{{t('users.identity.help')}}</p>
  <p v-if="error" role="alert">{{error}}</p>
  <Input v-model="issuer" :label="t('users.identity.issuer')" required />
  <Input v-model="subject" :label="t('users.identity.subject')" required />
  <Button type="submit" :loading="busy">{{t('users.identity.bind')}}</Button>
 </form>
</template>
