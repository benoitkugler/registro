<template>
  <v-card class="ml-2" title="Détails du dossier">
    <template #prepend>
      <v-badge
        inline
        :content="`ID: ${props.dossier.Dossier.Dossier.Id}`"
      ></v-badge>
    </template>
    <template #subtitle>
      Resp. :
      <v-tooltip>
        <template #activator="{ props: tooltipProps }">
          <a
            v-bind="tooltipProps"
            href="/annuaire"
            @click.prevent="goToPersonne(props.dossier.Dossier.IdResponsable)"
            >{{ props.dossier.Dossier.Responsable }}</a
          >
        </template>
        ID : {{ props.dossier.Dossier.IdResponsable }}
      </v-tooltip>
    </template>

    <!-- actions -->
    <template #append>
      <v-btn
        icon="mdi-pencil"
        @click="showEditDialog = true"
        class="mx-1"
        size="small"
      ></v-btn>

      <v-menu>
        <template #activator="{ props: menuProps }">
          <v-btn
            v-bind="menuProps"
            icon="mdi-dots-vertical"
            size="small"
            class="mx-1"
          >
          </v-btn>
        </template>
        <!-- actions -->
        <v-list density="compact">
          <v-list-item
            prepend-icon="mdi-email"
            @click="showMessage = true"
            title="Envoyer un message"
            subtitle="Notification par email"
          >
          </v-list-item>
          <v-list-item
            prepend-icon="mdi-invoice-send"
            @click="emit('sendFacture')"
            title="Envoyer une demande de règlement"
            subtitle="Notification par email"
          >
          </v-list-item>
          <v-divider thickness="1"></v-divider>
          <v-list-item
            prepend-icon="mdi-file-download"
            @click="openJustificatifs"
            title="Télécharger les justificatifs..."
            subtitle="Personnaliser le destinataire"
          >
          </v-list-item>
          <v-divider thickness="1"></v-divider>
          <v-list-item
            prepend-icon="mdi-cash-plus"
            @click="emit('createPaiement')"
            title="Ajouter un paiement"
          >
          </v-list-item>
          <v-list-item
            prepend-icon="mdi-cash-check"
            @click="emit('soldeFacture')"
            title="Solder le dossier"
            subtitle="Ajoute une remise spéciale"
          >
          </v-list-item>
          <v-divider></v-divider>
          <v-list-item
            prepend-icon="mdi-link"
            @click="showLinks = true"
            title="Afficher les identifiants"
          ></v-list-item>
          <v-divider></v-divider>
          <v-list-item
            prepend-icon="mdi-file-move"
            @click="showMergeCard = true"
            title="Fusionner vers ..."
          ></v-list-item>
          <v-divider></v-divider>
          <v-list-item @click="showDeleteDialog = true" title="Supprimer">
            <template #prepend>
              <v-icon color="red">mdi-delete</v-icon>
            </template>
          </v-list-item>
        </v-list>
      </v-menu>
    </template>

    <v-card-text>
      <v-row no-gutters>
        <!-- liste des participants -->
        <v-col align-self="center">
          <v-list dense>
            <v-list-item
              class="px-0"
              density="compact"
              v-for="p in props.dossier.Dossier.Participants"
              :title="Personnes.prenomN(p.Personne)"
              :subtitle="Camps.label(p.Camp)"
              @click.prevent="goToParticipant(p.Participant)"
              rounded
            >
              <template #prepend>
                <ParticipantIcon
                  :statut="p.Participant.Statut"
                ></ParticipantIcon>
              </template>
            </v-list-item>
          </v-list>
        </v-col>

        <!-- récap financier -->
        <v-col class="ml-2 mb-1 text-center" align-self="center" cols="5">
          <v-menu>
            <template #activator="{ props: menuProps }">
              <v-row no-gutters v-bind="menuProps">
                <v-col cols="12">
                  <v-chip class="mb-2" prepend-icon="mdi-cash-multiple">
                    Demandé : {{ props.dossier.Dossier.Bilan.Demande }}
                  </v-chip>
                </v-col>
                <v-col cols="12">
                  <v-chip
                    :color="
                      Formatters.colorStatutPaiement(
                        props.dossier.Dossier.Bilan.Statut,
                      )
                    "
                    prepend-icon="mdi-cash-check"
                  >
                    Payé : {{ props.dossier.Dossier.Bilan.Recu }}
                  </v-chip>
                </v-col>
              </v-row>
            </template>
            <FactureCard
              :dossier="props.dossier.Dossier"
              :show-justificatifs-attente="true"
            ></FactureCard>
          </v-menu>
        </v-col>
      </v-row>
      <!-- fil des messages -->
      <div class="overflow-y-auto" style="max-height: 65vh">
        <v-timeline side="end" class="mt-4" density="compact">
          <EventSwitch
            :event="event"
            v-for="(event, i) in events"
            :key="i"
            @edit-paiement="(p) => (paiementToUpdate = p)"
            @delete-message="(m) => emit('deleteMessage', m)"
          >
          </EventSwitch>
        </v-timeline>
      </div>
    </v-card-text>

    <!-- confirme delete dialog -->
    <v-dialog v-model="showDeleteDialog" max-width="600px">
      <v-card title="Supprimer le dossier">
        <v-card-text>
          Confirmez-vous la suppression du dossier et de ses participants ?
          <br /><br />

          Attention, cette opération est irréversible.
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn
            color="red"
            @click="
              emit('deleteDossier');
              showDeleteDialog = false;
            "
            >Supprimer</v-btn
          >
        </v-card-actions>
      </v-card>
    </v-dialog>

    <!-- dossier editor -->
    <v-dialog v-model="showEditDialog">
      <DossierEditor
        :dossier="props.dossier"
        :camps="props.camps"
        @updateDossier="(v) => emit('updateDossier', v)"
        @createParticipant="(v) => emit('createParticipant', v)"
        @updateParticipant="(v) => emit('updateParticipant', v)"
        @deleteParticipant="
          (id, notifyDirecteur) => emit('deleteParticipant', id, notifyDirecteur)
        "
        @expandParticipant="(v) => emit('expandParticipant', v)"
        @createAide="(v) => emit('createAide', v)"
        @updateAide="(v) => emit('updateAide', v)"
        @deleteAide="(v) => emit('deleteAide', v)"
        @deleteFileAide="(v) => emit('deleteFileAide', v)"
        @uploadFileAide="(f, v) => emit('uploadFileAide', f, v)"
        @validateQuotientFamilial="(v) => emit('validateQuotientFamilial', v)"
      >
      </DossierEditor>
    </v-dialog>

    <!-- paiement editor -->
    <v-dialog
      v-if="paiementToUpdate != null"
      :model-value="paiementToUpdate != null"
      @update:model-value="paiementToUpdate = null"
      max-width="600px"
    >
      <PaiementEditCard
        :paiement="paiementToUpdate"
        @update="
          (p) => {
            emit('updatePaiement', p);
            paiementToUpdate = null;
          }
        "
        @delete="
          emit('deletePaiement', paiementToUpdate);
          paiementToUpdate = null;
        "
      ></PaiementEditCard>
    </v-dialog>

    <!-- identifiants dialog -->
    <v-dialog v-model="showLinks" max-width="1000px">
      <v-card title="Liens et identifiants">
        <v-card-text>
          <v-row>
            <v-col align-self="center" cols="3">Espace personnel</v-col>
            <v-col align-self="center" class="text-truncate">
              <a :href="props.dossier.EspacepersoURL" target="_blank"
                >{{ props.dossier.EspacepersoURL }}
              </a>
            </v-col>
            <v-col align-self="center" cols="auto">
              <v-btn
                size="small"
                icon="mdi-content-copy"
                @click="copyEspacepersoURL"
              ></v-btn>
            </v-col>
          </v-row>
          <v-row v-for="account in props.dossier.BankAccounts">
            <v-col align-self="center" cols="3">{{ account.Label }}</v-col>
            <v-col align-self="center" cols="3">{{ account.Owner }}</v-col>
            <v-col align-self="center">{{ account.IBAN }}</v-col>
            <v-col align-self="center" cols="auto">
              <v-btn
                size="small"
                icon="mdi-content-copy"
                @click="() => copyBankIBAN(account.IBAN)"
              ></v-btn>
            </v-col>
          </v-row>
          <v-row>
            <v-col cols="3">Identification de virement</v-col>
            <v-col>
              {{ props.dossier.VirementCode }}
            </v-col>
            <v-col align-self="center" cols="auto">
              <v-btn
                size="small"
                icon="mdi-content-copy"
                @click="copyVirementCode"
              ></v-btn>
            </v-col>
          </v-row>
        </v-card-text>
      </v-card>
    </v-dialog>

    <!-- merge dialog -->
    <v-dialog v-model="showMergeCard" max-width="600px">
      <MergeCard
        :from="props.dossier.Dossier.Dossier.Id"
        @merge="
          (args) => {
            emit('mergeDossier', args);
            showMergeCard = false;
          }
        "
      ></MergeCard>
    </v-dialog>

    <!-- message dialog -->
    <v-dialog v-model="showMessage" max-width="600px">
      <v-card
        title="Nouveau message"
        subtitle="Envoie un message sur le fil de suivi et une notification par mail."
      >
        <v-card-text>
          <v-row>
            <v-col>
              <v-textarea
                rows="5"
                variant="outlined"
                v-model="messageContenu"
              ></v-textarea>
            </v-col>
          </v-row>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn
            :disabled="!messageContenu.length"
            @click.once="
              emit('sendMessage', messageContenu);
              showMessage = false;
            "
            >Envoyer</v-btn
          >
        </v-card-actions>
      </v-card>
    </v-dialog>

    <!-- justificatifs dialog -->
    <v-dialog
      :model-value="justificatifDest != null"
      @update:model-value="justificatifDest = null"
      max-width="800px"
    >
      <v-card
        title="Télécharger les justificatifs"
        subtitle="Le destinataire est initialisé depuis le responsable, et peut être modifié pour ce document."
        v-if="justificatifDest"
      >
        <v-card-text>
          <v-row>
            <v-col cols="12" md="6">
              <v-text-field
                density="compact"
                variant="outlined"
                label="Nom"
                v-model="justificatifDest.Nom"
              ></v-text-field>
            </v-col>
            <v-col cols="12" md="6">
              <v-text-field
                density="compact"
                variant="outlined"
                label="Prénom"
                v-model="justificatifDest.Prenom"
              ></v-text-field>
            </v-col>
            <v-col cols="12">
              <v-text-field
                density="compact"
                variant="outlined"
                label="Adresse"
                v-model="justificatifDest.Adresse"
              ></v-text-field>
            </v-col>
            <v-col cols="12" md="4">
              <v-text-field
                density="compact"
                variant="outlined"
                label="Code postal"
                v-model="justificatifDest.CodePostal"
              ></v-text-field>
            </v-col>
            <v-col cols="12" md="8">
              <v-text-field
                density="compact"
                variant="outlined"
                label="Ville"
                v-model="justificatifDest.Ville"
              ></v-text-field>
            </v-col>
          </v-row>
        </v-card-text>
        <v-card-actions>
          <v-spacer></v-spacer>
          <v-btn prepend-icon="mdi-download" @click="downloadAttestation"
            >Attestation de présence</v-btn
          >
          <v-btn prepend-icon="mdi-download" @click="downloadFacture"
            >Facture</v-btn
          >
        </v-card-actions>
      </v-card>
    </v-dialog>
  </v-card>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";
import {
  Acteur,
  type Aide,
  type AidesCreateIn,
  type CampItem,
  type Dossier,
  type DossierDetails,
  type DossiersMergeIn,
  type Event,
  type IdAide,
  type IdParticipant,
  type JustificatifDownloadIn,
  type Paiement,
  type Participant,
  type ParticipantsCreateIn,
  type QuotientFamilialValidateIn,
} from "../../../logic/api";
import {
  buildPseudoEvents,
  Camps,
  copyToClipboard,
  Formatters,
  Personnes,
  saveBlobAsFile,
} from "@/utils";
import PaiementEditCard from "./PaiementEditCard.vue";
import { controller } from "@/clients/backoffice/logic/logic";
import {
  goToParticipant,
  goToPersonne,
} from "@/clients/backoffice/plugins/router";
import MergeCard from "../MergeCard.vue";
import DossierEditor from "./editor/DossierEditor.vue";

const props = defineProps<{
  dossier: DossierDetails;
  camps: CampItem[];
}>();

const emit = defineEmits<{
  (e: "updateDossier", dossier: Dossier): void;
  (e: "deleteDossier"): void;
  (e: "mergeDossier", args: DossiersMergeIn): void;
  // participants
  (e: "createParticipant", participant: ParticipantsCreateIn): void;
  (e: "updateParticipant", participant: Participant): void;
  (e: "deleteParticipant", id: IdParticipant, notifyDirecteur: boolean): void;
  (e: "expandParticipant", participant: Participant): void;
  // aides
  (e: "createAide", args: AidesCreateIn): void;
  (e: "updateAide", aide: Aide): void;
  (e: "deleteAide", id: IdAide): void;
  (e: "deleteFileAide", id: IdAide): void;
  (e: "uploadFileAide", f: File, id: IdAide): void;
  // attestation de quotient familial
  (e: "validateQuotientFamilial", args: QuotientFamilialValidateIn): void;
  // paiements
  (e: "createPaiement"): void;
  (e: "updatePaiement", paiement: Paiement): void;
  (e: "deletePaiement", paiement: Paiement): void;
  (e: "soldeFacture"): void;
  // events
  (e: "sendMessage", contenu: string): void;
  (e: "deleteMessage", event: Event): void;
  (e: "sendFacture"): void;
}>();

defineExpose({ showEditPaiement, showEditDossier });

const events = computed(() =>
  buildPseudoEvents(
    props.dossier.Dossier,
    controller.isFondsSoutien ? Acteur.FondSoutien : Acteur.Backoffice,
  ),
);

const showDeleteDialog = ref(false);

const showEditDialog = ref(false);
function showEditDossier() {
  showEditDialog.value = true;
}

const paiementToUpdate = ref<Paiement | null>(null);
function showEditPaiement(paiement: Paiement) {
  paiementToUpdate.value = paiement;
}

const showLinks = ref(false);
async function copyEspacepersoURL() {
  await copyToClipboard(props.dossier.EspacepersoURL);
  controller.showMessage("Lien vers l'espace personnel copié.");
}
async function copyVirementCode() {
  await copyToClipboard(props.dossier.VirementCode);
  controller.showMessage("Identifiant de virement copié.");
}
async function copyBankIBAN(iban: string) {
  await copyToClipboard(iban);
  controller.showMessage("IBAN copié.");
}

const showMergeCard = ref(false);

const showMessage = ref(false);
const messageContenu = ref("");

const justificatifDest = ref<JustificatifDownloadIn | null>(null);

async function openJustificatifs() {
  const responsable = await controller.PersonnesLoad({
    id: props.dossier.Dossier.IdResponsable,
  });
  if (responsable === undefined) return;

  justificatifDest.value = {
    IdDossier: props.dossier.Dossier.Dossier.Id,
    Nom: responsable.Nom,
    Prenom: responsable.Prenom,
    Adresse: responsable.Adresse,
    CodePostal: responsable.CodePostal,
    Ville: responsable.Ville,
  };
}

async function downloadAttestation() {
  if (!justificatifDest.value) return;
  const res = await controller.DossiersDownloadAttestationPresence(
    justificatifDest.value,
  );
  if (res === undefined) return;
  saveBlobAsFile(res.blob, res.filename);
}

async function downloadFacture() {
  if (!justificatifDest.value) return;
  const res = await controller.DossiersDownloadFacture(justificatifDest.value);
  if (res === undefined) return;
  saveBlobAsFile(res.blob, res.filename);
}
</script>
