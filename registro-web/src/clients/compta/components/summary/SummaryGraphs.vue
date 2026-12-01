<template>
  <v-col cols="12" md="2">
    <Bar
      :options="{
        plugins: { legend: { display: false } },
        aspectRatio: 0.6,
      }"
      :data="{
        labels: [
          `Pensions simulées (${CurrencyLabels[camp.BudgetPrevisionnelSimule.Pensions.Currency]})`,
          `Dépenses simulées (${CurrencyLabels[camp.BudgetPrevisionnelSimule.Depenses.Currency]})`,
          `Pensions réelles (${CurrencyLabels[camp.BudgetReel.Pensions.Currency]})`,
          `Dépenses réelles (${CurrencyLabels[camp.BudgetReel.Depenses.Currency]})`,
        ],
        datasets: [
          {
            label: '',
            data: [
              camp.BudgetPrevisionnelSimule.Pensions.Cent / 100,
              camp.BudgetPrevisionnelSimule.Depenses.Cent / 100,
              camp.BudgetReel.Pensions.Cent / 100,
              camp.BudgetReel.Depenses.Cent / 100,
            ],
            backgroundColor: ['teal', 'pink', 'green', 'orange'],
          },
        ],
      }"
    ></Bar>
  </v-col>
  <v-col cols="12" md="3">
    <Pie
      :options="{
        plugins: {
          legend: { display: true },
          autocolors: {
            mode: 'data',
          },
        },
        aspectRatio: 1.4,
      }"
      :data="{
        labels: ventilations.map((v) => VentilationLabels[v.ventilation]),
        datasets: [
          {
            label: `Répartition des dépenses réelles (${CurrencyLabels[camp.DepenseGraph.Currency]})`,
            data: ventilations.map((v) => v.cent / 100),
          },
        ],
      }"
    ></Pie>
  </v-col>
</template>

<script lang="ts" setup>
import {
  CurrencyLabels,
  Ventilation,
  VentilationLabels,
  type CampSummary,
} from "../../logic/api";

import { Bar, Pie } from "vue-chartjs";

import autocolors from "chartjs-plugin-autocolors";

import {
  Chart as ChartJS,
  Title,
  Tooltip,
  Legend,
  BarElement,
  ArcElement,
  CategoryScale,
  LinearScale,
} from "chart.js";
import { computed } from "vue";

ChartJS.register(
  Title,
  Tooltip,
  Legend,
  BarElement,
  ArcElement,
  CategoryScale,
  LinearScale,
  autocolors,
);

const props = defineProps<{
  camp: CampSummary;
}>();

// filter zeros
const ventilations = computed(() =>
  props.camp.DepenseGraph.Cents.map((cent, c) => ({
    ventilation: c as Ventilation,
    cent,
  })).filter((v) => v.cent != 0),
);
</script>
