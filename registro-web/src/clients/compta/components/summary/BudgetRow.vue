<template>
  <tr>
    <td style="width: 300px" class="pa-1">
      <v-list-item
        :title="props.title"
        :subtitle="props.subtitle"
        @click="emit('click')"
        rounded
        class="mx-0 px-1"
      >
      </v-list-item>
    </td>
    <td class="text-center">
      {{ Formatters.montant(props.budget.Pensions) }}
    </td>
    <td class="text-center">
      {{ Formatters.montant(props.budget.Depenses) }}
    </td>
    <td class="text-center">
      {{ Formatters.montant(props.budget.DepensesJourInscrit) }}
    </td>
    <td class="text-center">{{ props.budget.Marge }}%</td>
  </tr>
</template>

<script lang="ts" setup>
import { Formatters } from "@/utils";
import type { BudgetSummary } from "../../logic/api";

const props = defineProps<{
  title: string;
  subtitle: string;
  budget: BudgetSummary;
}>();

const emit = defineEmits<{
  (e: "click"): void;
}>();
</script>
