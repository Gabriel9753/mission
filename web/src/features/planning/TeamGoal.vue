<script setup lang="ts">
import OptionMenu from '../../shared/ui/OptionMenu.vue'
import { t } from '../../shared/i18n/language'
import { computed, onMounted, ref } from 'vue'
import { account, api, usePageRead } from '../../app/session'
import { dateLabel, duration, useAction, type Goal, type Task } from '../../shared/planner'
import PeriodNav from '../time/PeriodNav.vue'
import TaskSettings from './TaskSettings.vue'
import CreatedStamp from '../../shared/ui/CreatedStamp.vue'

type TeamTask = Task & { assigneeId: number | null; canDelete: boolean }
type Member = { id: number; username: string }
type Contribution = { username: string; seconds: number }
type Team = { members: Member[]; tasks: TeamTask[]; contributions: Contribution[] }
const props = defineProps<{ goal: Goal }>()
const read = usePageRead()
const result = ref<{ week: string; team: Team }>()
const assignees = computed(() => [
  { value: null, label: 'Unverteilt' },
  ...(result.value?.team.members ?? []).map(member => ({ value: member.id, label: member.username, literal: true })),
])
const username = ref('')
const draft = ref<TeamTask>()
const confirmOnOpen = ref(false)
const { busy, error, run } = useAction()
const total = computed(() => result.value?.team.contributions.reduce((sum, item) => sum + item.seconds, 0) ?? 0)

async function load(day = result.value?.week ?? '') {
  result.value = await read('/team?id=' + props.goal.id + '&day=' + encodeURIComponent(day))
}

function edit(task?: TeamTask, confirm = false) {
  error.value = ''
  confirmOnOpen.value = confirm
  draft.value = task ? { ...task } : { id: 0, title: '', notes: '', goalId: props.goal.id, day: null, completedAt: null, assigneeId: null, canDelete: false }
}

function deleteTask() {
  const task = draft.value
  if (!task?.id) return
  void run(async () => {
    await api('/tasks/delete', { id: task.id })
    draft.value = undefined
    await load()
  })
}

function save() {
  const task = draft.value
  if (!task) return
  void run(async () => {
    await api('/team/tasks', { ...task, day: task.day || null })
    draft.value = undefined
    await load()
  })
}

function membership(remove = false, member = username.value) {
  void run(async () => {
    await api('/team/members', { goalId: props.goal.id, username: member, remove })
    if (!remove) username.value = ''
    await load()
  })
}

onMounted(() => run(load))
</script>

<template>
  <section class="team-section panel" :aria-label="t('Gemeinsames Ziel')">
    <div class="page-heading">
      <h3>{{ t('Aufgaben') }}</h3>
      <button v-if="!goal.archived" class="primary" :disabled="busy" @click="edit()">{{ t('Teamaufgabe hinzufügen') }}</button>
    </div>
    <p v-if="error && !draft" class="notice" role="alert">{{ t(error) }}</p>
    <TaskSettings v-if="draft" :key="draft.id" v-model:title="draft.title" v-model:notes="draft.notes" :created-at="draft.createdAt"
                  :existing="!!draft.id" :completed="!!draft.completedAt" :deletable="draft.canDelete" :confirm-on-open="confirmOnOpen"
                  :busy="busy" :error="error" @close="draft = undefined; error = ''" @save="save" @delete="deleteTask">
      <div class="form-row">
        <div class="field"><span>{{ t('Zuständig') }}</span>
          <OptionMenu v-model="draft.assigneeId" :label="t('Zuständig')" :options="assignees" />
        </div>
        <label class="field">{{ t('Geplant für') }}<input v-model="draft.day" type="date"></label>
      </div>
    </TaskSettings>
    <template v-if="result">
      <ul v-if="result.team.tasks.length" class="rows">
        <li v-for="task in result.team.tasks" :key="task.id" class="creation-row" :class="'goal-' + goal.color">
          <div class="team-task-content">
            <div class="task-heading creation-heading"><CreatedStamp :value="task.createdAt" /><strong class="goal-label">{{ task.title }}</strong></div>
            <p class="muted">{{ result.team.members.find(member => member.id === task.assigneeId)?.username ?? t('Unverteilt') }}
              <template v-if="task.day"> · {{ dateLabel(task.day) }}</template><template v-if="task.completedAt"> {{ t('· Erledigt') }}</template>
            </p>
          </div>
          <button v-if="!goal.archived" class="secondary" @click="edit(task)">{{ t('Bearbeiten') }}</button>
          <button v-else-if="task.canDelete" class="delete-link" @click="edit(task, true)">{{ t('Löschen') }}</button>
        </li>
      </ul>
      <p v-else class="muted">{{ t('Noch keine Teamaufgaben.') }}</p>
      <h3>{{ t('Wochenstunden') }}</h3>
      <div class="actions">
        <PeriodNav :day="result.week" :step="7" :current-label="t('Diese Woche')" :busy="busy" @change="day => run(() => load(day))" />
        <strong>{{ duration(total) }} {{ t('gesamt') }}</strong>
      </div>
      <ul class="rows">
        <li v-for="item in result.team.contributions" :key="item.username"><span>{{ item.username }}</span><strong>{{ duration(item.seconds) }}</strong></li>
      </ul>
      <h3>{{ t('Mitglieder') }}</h3>
      <ul class="rows">
        <li v-for="member in result.team.members" :key="member.id">
          <span>{{ member.username }}</span>
          <button v-if="goal.owner && member.username !== account?.username" class="secondary" :disabled="busy" @click="membership(true, member.username)">{{ t('Entfernen') }}</button>
        </li>
      </ul>
    </template>
    <form v-if="goal.owner" class="actions member-form" @submit.prevent="membership()">
      <label class="field">{{ t('Benutzername') }}<input v-model="username" required maxlength="32" autocapitalize="none"></label>
      <button class="primary" :disabled="busy">{{ t('Mitglied hinzufügen') }}</button>
    </form>
  </section>
</template>
