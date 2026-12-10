import AltTextForm from '../Components/Forms/AltTextForm'
import AnchorTextForm from '../Components/Forms/AnchorTextForm'
import AriaChildValidForm from '../Components/Forms/AriaChildValidForm'
import AriaHiddenForm from '../Components/Forms/AriaHiddenForm'
import AriaRoleForm from '../Components/Forms/AriaRoleForm'
import BlockquoteForm from '../Components/Forms/BlockquoteForm'
import ContrastForm from '../Components/Forms/ContrastForm'
import EmbeddedContentTitleForm from '../Components/Forms/EmbeddedContentTitleForm'
import EmbeddedContentReviewForm from '../Components/Forms/EmbeddedContentReviewForm'
import EmphasisForm from '../Components/Forms/EmphasisForm'
import FocusVisibleForm from '../Components/Forms/FocusVisibleForm'
import HeadingEmptyForm from '../Components/Forms/HeadingEmptyForm'
import HeadingStyleForm from '../Components/Forms/HeadingStyleForm'
import InlineCSSForm from '../Components/Forms/InlineCSSForm'
import KeyboardTabbableForm from '../Components/Forms/KeyboardTabbableForm'
import LabelForm from '../Components/Forms/LabelForm'
import LandmarkForm from '../Components/Forms/LandmarkForm'
import LanguageForm from '../Components/Forms/LanguageForm'
import ListForm from '../Components/Forms/ListForm'
import SelectValidIdForm from '../Components/Forms/SelectValidIdForm'
import SensoryMisuseForm from '../Components/Forms/SensoryMisuseForm'
import TabbableInvisibleForm from '../Components/Forms/TabbableInvisibleForm'
import TableCaptionForm from '../Components/Forms/TableCaptionForm'
import TableHeadersForm from '../Components/Forms/TableHeadersForm'
import InteractiveRoleForm from '../Components/Forms/InteractiveRoleForm'

import UfixitReviewOnly from '../Components/Forms/UfixitReviewOnly'

// These form names strictly match the translation keys in the language files (e.g. en.json).
export const formNames = {
  ALT_TEXT: 'alt_text',
  ANCHOR_TEXT: 'anchor_text',
  ARIA_ATTRIBUTE: 'aria_attribute',
  ARIA_CHILD_VALID: 'aria_child_valid',
  ARIA_HIDDEN: 'aria_hidden',
  ARIA_ROLE: 'aria_role',
  BLOCKQUOTE: 'blockquote',
  CONTRAST: 'contrast',
  TABBABLE_INVISIBLE: 'tabbable_invisible',
  EMBEDDED_CONTENT_TITLE: 'embedded_content_title',
  EMBEDDED_CONTENT_REVIEW: 'embedded_content_review',
  EMPHASIS: 'emphasis',
  FOCUS_VISIBLE: 'focus_visible',
  HEADING_EMPTY: 'heading_empty',
  HEADING_STYLE: 'heading_style',
  INVALID_ATTRIBUTE: 'invalid_attribute',
  INLINE_CSS: 'inline_css',
  KEYBOARD_TABBABLE: 'keyboard_tabbable',
  INTERACTIVE_ROLE: 'interactive_role',
  LABEL: 'label',
  LANDMARK: 'landmark',
  LANGUAGE: 'language',
  LIST: 'list',
  SELECT_VALID_ID: 'select_valid_id',
  SENSORY_MISUSE: 'sensory_misuse',
  TABLE_CAPTION: 'table_caption',
  TABLE_HEADERS: 'table_headers',

  REVIEW_ONLY: 'review_only',
}

export const disabilityTypes = {
  COGNITIVE: 'cognitive',
  HEARING: 'hearing',
  LANGUAGE: 'language',
  MOTOR: 'motor',
  VISUAL: 'visual',
}

const formTypes = {
  [formNames.ALT_TEXT]: AltTextForm,
  [formNames.ANCHOR_TEXT]: AnchorTextForm,
  [formNames.ARIA_CHILD_VALID]: AriaChildValidForm,
  [formNames.ARIA_HIDDEN]: AriaHiddenForm,
  [formNames.ARIA_ROLE]: AriaRoleForm,
  [formNames.BLOCKQUOTE]: BlockquoteForm,
  [formNames.CONTRAST]: ContrastForm,
  [formNames.EMBEDDED_CONTENT_TITLE]: EmbeddedContentTitleForm,
  [formNames.EMBEDDED_CONTENT_REVIEW]: EmbeddedContentReviewForm,
  [formNames.EMPHASIS]: EmphasisForm,
  [formNames.FOCUS_VISIBLE]: FocusVisibleForm,
  [formNames.HEADING_EMPTY]: HeadingEmptyForm,
  [formNames.HEADING_STYLE]: HeadingStyleForm,
  [formNames.INLINE_CSS]: InlineCSSForm,
  [formNames.KEYBOARD_TABBABLE]: KeyboardTabbableForm,
  [formNames.INTERACTIVE_ROLE]: InteractiveRoleForm,
  [formNames.LABEL]: LabelForm,
  [formNames.LANDMARK]: LandmarkForm,
  [formNames.LANGUAGE]: LanguageForm,
  [formNames.LIST]: ListForm,
  [formNames.SELECT_VALID_ID]: SelectValidIdForm,
  [formNames.SENSORY_MISUSE]: SensoryMisuseForm,
  [formNames.TABBABLE_INVISIBLE]: TabbableInvisibleForm,
  [formNames.TABLE_CAPTION]: TableCaptionForm,
  [formNames.TABLE_HEADERS]: TableHeadersForm,

  [formNames.REVIEW_ONLY]: UfixitReviewOnly,
}

// Classify forms by error types to use for helper elements
export const FORM_CLASSIFICATIONS = {
  ALT_TEXT_RELATED : [
    formNames.ALT_TEXT,            
    formNames.ANCHOR_TEXT,
    formNames.BLOCKQUOTE,
    formNames.TABBABLE_INVISIBLE,
    formNames.EMBEDDED_CONTENT_TITLE,
    formNames.LABEL,
    formNames.LANDMARK,
    formNames.SELECT_VALID_ID
  ],

  CLICKABLE_RELATED: [
    formNames.SELECT_VALID_ID
  ],

  CONTRAST_RELATED: [
    formNames.CONTRAST,
  ],

  HEADINGS_RELATED : [
    formNames.HEADING_EMPTY,
    formNames.HEADING_STYLE
  ],

  LIST_RELATED: [
    formNames.LIST
  ],

  MULTI_PART_RELATED: [
    formNames.ARIA_CHILD_VALID
  ],

  SENSORY_RELATED: [
    formNames.SENSORY_MISUSE
  ],

  VALID_ID_RELATED: [
    formNames.SELECT_VALID_ID
  ]
}

// Using the formNames as the only values prevents typos and other errors.
const rulesToFormNameMap = {
  // Equal Access Rules
  aria_graphic_labelled: formNames.ALT_TEXT,
  aria_img_labelled: formNames.ALT_TEXT,
  canvas_content_described: formNames.ALT_TEXT,
  imagebutton_alt_exists: formNames.ALT_TEXT,
  imagemap_alt_exists: formNames.ALT_TEXT,
  img_alt_background: formNames.ALT_TEXT,
  img_alt_decorative: formNames.ALT_TEXT,
  img_alt_misuse: formNames.ALT_TEXT,
  img_alt_null: formNames.ALT_TEXT,
  img_alt_redundant: formNames.ALT_TEXT,
  img_alt_valid: formNames.ALT_TEXT,
  img_ismap_misuse: formNames.ALT_TEXT,
  style_background_decorative: formNames.ALT_TEXT,
  svg_graphics_labelled: formNames.ALT_TEXT,

  a_text_purpose: formNames.ANCHOR_TEXT,
  area_alt_exists: formNames.ANCHOR_TEXT,

  aria_child_valid: formNames.ARIA_CHILD_VALID,

  aria_hidden_nontabbable: formNames.ARIA_HIDDEN,

  aria_role_valid: formNames.ARIA_ROLE,
  aria_role_allowed: formNames.ARIA_ROLE,

  blockquote_cite_exists: formNames.BLOCKQUOTE,

  text_contrast_sufficient: formNames.CONTRAST,
  
  applet_alt_exists: formNames.EMBEDDED_CONTENT_TITLE,
  embed_alt_exists: formNames.EMBEDDED_CONTENT_TITLE,
  frame_title_exists: formNames.EMBEDDED_CONTENT_TITLE,
  media_alt_brief: formNames.EMBEDDED_CONTENT_TITLE,
  media_alt_exists: formNames.EMBEDDED_CONTENT_TITLE,
  object_text_exists: formNames.EMBEDDED_CONTENT_TITLE,

  caption_track_exists: formNames.EMBEDDED_CONTENT_REVIEW,
  frame_src_valid: formNames.EMBEDDED_CONTENT_REVIEW,
  media_audio_transcribed: formNames.EMBEDDED_CONTENT_REVIEW,
  media_keyboard_controllable: formNames.EMBEDDED_CONTENT_REVIEW,
  media_live_captioned: formNames.EMBEDDED_CONTENT_REVIEW,
  media_track_available: formNames.EMBEDDED_CONTENT_REVIEW,

  style_color_misuse: formNames.EMPHASIS,

  style_focus_visible: formNames.FOCUS_VISIBLE,

  heading_content_exists: formNames.HEADING_EMPTY,

  heading_markup_misuse: formNames.HEADING_STYLE,
  text_block_heading: formNames.HEADING_STYLE,

  text_spacing_valid: formNames.INLINE_CSS,

  widget_tabbable_exists: formNames.INTERACTIVE_ROLE,

  aria_accessiblename_exists: formNames.LABEL,
  aria_application_labelled: formNames.LABEL,
  aria_application_label_unique: formNames.LABEL,
  aria_widget_labelled: formNames.LABEL,
  element_accesskey_labelled: formNames.LABEL,
  label_name_visible: formNames.LABEL,

  aria_article_label_unique: formNames.LANDMARK,
  aria_banner_label_unique: formNames.LANDMARK,
  aria_complementary_label_unique: formNames.LANDMARK,
  aria_complementary_labelled: formNames.LANDMARK,
  aria_contentinfo_label_unique: formNames.LANDMARK,
  aria_document_label_unique: formNames.LANDMARK,
  aria_form_label_unique: formNames.LANDMARK,
  aria_landmark_name_unique: formNames.LANDMARK,
  aria_main_label_unique: formNames.LANDMARK,
  aria_navigation_label_unique: formNames.LANDMARK,
  aria_region_label_unique: formNames.LANDMARK,
  aria_region_labelled: formNames.LANDMARK,
  aria_search_label_unique: formNames.LANDMARK,
  aria_toolbar_label_unique: formNames.LANDMARK,
  form_label_unique: formNames.LANDMARK,

  element_lang_valid: formNames.LANGUAGE,

  list_children_valid: formNames.LIST,
  list_markup_review: formNames.LIST,
  list_structure_proper: formNames.LIST,

  aria_id_unique: formNames.SELECT_VALID_ID,
  aria_complementary_label_visible: formNames.SELECT_VALID_ID,

  text_sensory_misuse: formNames.SENSORY_MISUSE,

  element_tabbable_visible: formNames.TABBABLE_INVISIBLE,

  table_caption_empty: formNames.TABLE_CAPTION,

  table_headers_exists: formNames.TABLE_HEADERS,
  table_headers_related: formNames.TABLE_HEADERS,
  table_layout_linearized: formNames.TABLE_HEADERS,
  table_structure_misuse: formNames.TABLE_HEADERS,
}

/* When a REVIEW_ONLY rule uses the same summary as another rule, add it here.
   The key is the name of the rule, and the value is the en.json translation that should be used. */
export const sharedRuleSummaries = {
  aria_attribute_conflict: 'rule.summary.aria_attribute_allowed',
  blink_elem_deprecated: 'rule.summary.blink_css_review',
  combobox_active_descendant: 'rule.summary.aria_activedescendant_valid',
  combobox_design_valid: 'rule.summary.aria_activedescendant_valid',
  element_mouseevent_keyboard: 'rule.summary.aria_keyboard_handler_exists',
  form_font_color: 'form.emphasis.summary',
  input_fields_grouped: 'rule.summary.input_checkboxes_grouped',
  input_onchange_review: 'rule.summary.form_interaction_review',
  label_ref_valid: 'rule.summary.input_label_exists',
  script_onclick_misuse: 'rule.summary.script_onclick_avoid',
}

/* When a REVIEW_ONLY rule uses the same description as another rule, add it here.
   The key is the name of the rule, and the value is the en.json translation that should be used. */
export const sharedRuleDescriptions = {
  a_target_warning: 'rule.desc.meta_refresh_delay',
  aria_activedescendant_tabindex_valid: 'form.keyboard_tabbable.learn_more',
  aria_attribute_conflict: 'rule.desv.aria_attribute_allowed',
  aria_attribute_exists: 'rule.desc.aria_attribute_allowed',
  aria_attribute_required: 'rule.desc.aria_attribute_allowed',
  aria_attribute_value_valid: 'rule.desc.aria_attribute_allowed',
  aria_child_tabbable: 'form.keyboard_tabbable.learn_more',
  aria_contentinfo_single: 'rule.desc.aria_banner_single',
  blink_elem_deprecated: 'rule.desc.blink_css_review',
  combobox_active_descendant: 'rule.desc.aria_activedescendant_valid',
  combobox_design_valid: 'rule.desc.aria_activedescendant_valid',
  combobox_focusable_elements: 'rule.desc.aria_activedescendant_valid',
  element_mouseevent_keyboard: 'rule.desc.aria_keyboard_handler_exists',
  element_scrollable_tabbable: 'form.keyboard_tabbable.learn_more',
  element_tabbable_role_valid: 'form.keyboard_tabbable.learn_more',
  form_font_color: 'form.emphasis.learn_more',
  form_submit_review: 'rule.desc.form_submit_button_exists',
  iframe_interactive_tabbable: 'form.keyboard_tabbable.learn_more',
  input_fields_grouped: 'rule.desc.input_checkboxes_grouped',
  input_onchange_review: 'rule.desc.form_interaction_review',
  select_options_grouped: 'rule.desc.input_checkboxes_grouped',
  script_onclick_misuse: 'rule.desc.script_focus_blur_review',
  script_select_review: 'rule.desc.script_focus_blur_review',
  widget_tabbable_single: 'rule.desc.widget_tabbable_exists'
}

export function formFromIssue(activeIssue) {
  if (activeIssue) {
    const ruleId = activeIssue.scanRuleId
    // Get the form name based on the ruleId
    if (rulesToFormNameMap.hasOwnProperty(ruleId)) {
      const formName = rulesToFormNameMap[ruleId]
      // Get the form component based on the form name
      if (formTypes.hasOwnProperty(formName)) {
        return formTypes[formName]
      }
    }
  }
  return UfixitReviewOnly
}

export function formNameFromRule(ruleId) {
  
  if (rulesToFormNameMap.hasOwnProperty(ruleId)) {
    return rulesToFormNameMap[ruleId]
  }
  if (!ruleId || ruleId == ''){
    return '---'
  }

  // If the ruleId is not found, return a default form name
  return formNames.REVIEW_ONLY
}

export function disabilitiesFromRule(ruleId) {
  let disabilities = []
  if (rulesToFormNameMap.hasOwnProperty(ruleId)) {
    let formName = rulesToFormNameMap[ruleId]
    switch (formName) {
      case formNames.ALT_TEXT:
      case formNames.ARIA_ATTRIBUTE:
      case formNames.ARIA_ROLE:
      case formNames.CONTRAST:
        disabilities = [disabilityTypes.VISUAL]
        break
      case formNames.ARIA_HIDDEN:
      case formNames.FOCUS_VISIBLE:
      case formNames.KEYBOARD_TABBABLE:
      case formNames.INTERACTIVE_ROLE:
      case formNames.LANDMARK:
        disabilities = [disabilityTypes.MOTOR, disabilityTypes.VISUAL]
        break
      case formNames.ANCHOR_TEXT:
      case formNames.BLOCKQUOTE:
      case formNames.EMBEDDED_CONTENT_TITLE:
      case formNames.EMPHASIS:
      case formNames.HEADING_STYLE:
      case formNames.INLINE_CSS:
      case formNames.LABEL:
        disabilities = [disabilityTypes.COGNITIVE, disabilityTypes.VISUAL]
        break
      case formNames.LANGUAGE:
        disabilities = [disabilityTypes.COGNITIVE, disabilityTypes.LANGUAGE, disabilityTypes.VISUAL]
        break
      case formNames.LIST:
      case formNames.SELECT_VALID_ID:
      case formNames.TABLE_CAPTION:
      case formNames.TABLE_HEADERS:
        disabilities = [disabilityTypes.COGNITIVE, disabilityTypes.VISUAL]
        break
      case formNames.INVALID_ATTRIBUTE:
      case formNames.ARIA_CHILD_VALID:
      case formNames.TABBABLE_INVISIBLE:
      case formNames.HEADING_EMPTY:
        disabilities = [disabilityTypes.COGNITIVE, disabilityTypes.MOTOR, disabilityTypes.VISUAL]
        break
      case formNames.LANGUAGE:
      case formNames.SENSORY_MISUSE:
        disabilities = [disabilityTypes.COGNITIVE, disabilityTypes.LANGUAGE, disabilityTypes.VISUAL]
        break
      case formNames.EMBEDDED_CONTENT_REVIEW:
        disabilities = [disabilityTypes.COGNITIVE, disabilityTypes.HEARING, disabilityTypes.LANGUAGE, disabilityTypes.VISUAL]        
        break
      default:
        disabilities = []
        break
    }
    return disabilities
  } else {
    switch (ruleId) {
      case 'aria_activedescendant_tabindex_valid':
      case 'download_keyboard_controllable':
      case 'element_scrollable_tabbable':
      case 'element_tabbable_role_valid':
      case 'iframe_interactive_tabbable':
        disabilities = [disabilityTypes.MOTOR]
        break
      case 'aria_activedescendant_valid':
      case 'aria_attribute_allowed':
      case 'aria_attribute_conflict':
      case 'aria_attribute_exists':
      case 'aria_attribute_redundant':
      case 'aria_attribute_required':
      case 'aria_attribute_value_valid':
      case 'img_longdesc_misuse':
      case 'meta_viewport_zoomable':
      case 'noembed_content_exists':
      case 'style_background_decorative':
      case 'style_highcontrast_visible':
      case 'style_viewport_resizable':
      case 'table_summary_redundant':
        disabilities = [disabilityTypes.VISUAL]
        break
      case 'a_target_warning':
      case 'aria_banner_single':
      case 'blink_css_review':
      case 'blink_elem_deprecated':
      case 'combobox_active_descendant':
      case 'combobox_autocomplete_valid':
      case 'combobox_design_valid':
      case 'combobox_focusable_elements':
      case 'error_message_exists':
      case 'figure_label_exists':
      case 'form_font_color':
      case 'form_submit_button_exists':
      case 'input_onchange_review':
      case 'marquee_elem_avoid':
      case 'media_autostart_controllable':
        disabilities = [disabilityTypes.COGNITIVE, disabilityTypes.VISUAL]
        break
      case 'application_content_accessible':
      case 'aria_banner_single':
      case 'aria_child_tabbable':
      case 'aria_contentinfo_misuse':
      case 'aria_contentinfo_single':
      case 'aria_eventhandler_role_valid':
      case 'aria_keyboard_handler_exists':
      case 'download_keyboard_controllable':
      case 'element_mouseevent_keyboard':
      case 'element_orientation_unlocked':
      case 'fieldset_label_valid':
      case 'fieldset_legend_valid':
      case 'frame_src_valid':
      case 'input_checkboxes_grouped':
      case 'input_fields_grouped':
      case 'script_onclick_avoid':
      case 'script_onlick_misuse':
      case 'select_options_grouped':
      case 'skip_main_described':
      case 'skip_main_exists':
      case 'table_aria_descendants':
      case 'widget_tabbable_single':
        disabilities = [disabilityTypes.MOTOR, disabilityTypes.VISUAL]
        break
      case 'aria_descendant_valid':
      case 'aria_main_label_visible':
      case 'aria_parent_required':
      case 'combobox_haspopup_valid':
      case 'combobox_popup_reference':
      case 'element_tabbable_visible':
      case 'form_interaction_review':
      case 'input_autocomplete_valid':
      case 'input_haspopup_conflict':
      case 'input_label_after':
      case 'input_label_before':
      case 'input_label_exists':
      case 'input_label_visible':
      case 'input_onchange_review':
      case 'label_content_exists':
      case 'label_ref_valid':
      case 'meta_refresh_delay':
      case 'script_focus_blur_review':
      case 'script_onclick_misuse':
      case 'script_select_review':
      case 'style_hover_persistent':
      case 'table_caption_nested':
      case 'table_headers_ref_valid':
      case 'table_scope_valid':
        disabilities = [disabilityTypes.COGNITIVE, disabilityTypes.MOTOR, disabilityTypes.VISUAL]
        break
      case 'dir_attribute_valid':
      case 'text_whitespace_valid':
        disabilities = [disabilityTypes.COGNITIVE, disabilityTypes.LANGUAGE, disabilityTypes.VISUAL]
        break
      default:
        disabilities = []
        break
    }
    return disabilities
  }
}
