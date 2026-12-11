import * as Html from "./Html";
import { ISSUE_STATE, MEDIA_FILE_TYPES, VALID_IMAGE_TAGS } from "./Constants";
import { groupListIssues } from './Lists' 
import { formNames, formNameFromRule } from './Ufixit'

/** With all of the data inconsistency between the old and new issues, we need to double-check some things:
 *    1. If the issue is ACTIVE (found in the scan) but should be ignored, either because of the old
 *      "phpally-ignore" class or the new "udoit-ignore-rule-id" classes. These are no longer filtered out
 *      during the backend scan.
 *    2. If the issue is old, it will have code in the "html" field, but no xpath. If it is new, it will have an
 *      xpath but no source html code. The database is now storing these in 'issue' table as follows:
 *      - html: the xpath for the issue
 *      - preview_html: the source html for the issue
 *      - new_html: the edited source used when saving or marking the issue as resolved
 *    3. To avoid confusion, once we take data out of the database, we are formatting the issue object with more
 *      understandable fields: xpath, sourceHtml, and newHtml.
 **/

const checkAriaHiddenNontabbable = (issue, element, parsedDocument) => {
  // This issue looks to see if the element is in a working toggle, like an accordion.
  // I will assume that if the toggle-able element has an id, and another element has
  // the matching `aria-controls` attribute, then this one is fine.
  let ariaHiddenParentElement = element.closest('[aria-hidden="true"]');
  if (!ariaHiddenParentElement) {
    return false;
  }

  let hiddenElementId = Html.getAttribute(ariaHiddenParentElement, 'id');
  if (hiddenElementId) {
    // If another element controls the element with the `aria-hidden` attribute, ignore this error.
    if (parsedDocument.querySelector(`[aria-controls="${hiddenElementId}"]`)) {
      return true;
    }
  }

  return false;
}

const checkAriaRoleValid = (issue, element) => {
  const tagName = Html.getTagName(element)?.toLowerCase();
  if (VALID_IMAGE_TAGS.includes(tagName)) {
    issue.scanRuleId = "img_alt_valid";
  }
  return false;
}

const checkElementTabbableVisible = (issue, element) => {
  const tagName = Html.getTagName(element)?.toLowerCase();
  if (tagName === "a") {
    issue.scanRuleId = "a_text_purpose";
  } else if (tagName === "area") {
    issue.scanRuleId = "area_alt_exists";
  }
  return false;
}

const checkTextBlockHeading = (issue, element) => {
  let issueIgnored = false;

  // For the text_block_heading rule, we need to check if the element is inside a table cell.
  let parentElement = element.parentElement;
  while (parentElement) {
    if (
      parentElement.tagName.toLowerCase() === "th" ||
      parentElement.tagName.toLowerCase() === "td"
    ) {
      issueIgnored = true;
    } else if (
      issueIgnored &&
      parentElement.tagName.toLowerCase() === "table"
    ) {
      // If the table is decorative, there may be a valid reason for heading elements inside it.
      let role = parentElement.getAttribute("role");
      let ariaHidden = parentElement.getAttribute("aria-hidden");
      if (
        (role && role === "presentation") ||
        (ariaHidden && ariaHidden === "true")
      ) {
        issueIgnored = false;
      }
    }
    parentElement = parentElement.parentElement;
  }

  return issueIgnored;
};

const checkStyleColorMisuse = (issue, element) => {
  let tagName = element.tagName.toLowerCase();
  if (tagName === "img" || tagName === "svg") {
    return true;
  }

  return false;
};

const checkTableHeadersRelated = (issue, element) => {
  let parentTable = element.closest('table');
  if (parentTable) {
    issue.xpath = Html.findXpathFromElement(parentTable);
    issue.sourceHtml = Html.toString(parentTable);
  }
  return false;
}

const checkTableLayoutLinearized = (issue, element) => {
  const tagName = Html.getTagName(element)?.toLowerCase();
  if (tagName === 'table') {
    // If the table only has one cell, there is nothing to linearize.
    if (element.rows?.length === 1 && element.rows[0].cells?.length === 1) {
      return true;
    }
  }
  return false;
}

const checkTextContrastSufficient = (issue, element, parsedDocument) => {
  if (!element || !parsedDocument) {
    return false;
  }

  // Helper to get inline style for an element
  function getInlineStyle(el, property) {
    if (!el || !el.hasAttribute("style")) return "";
    const styleAttr = el.getAttribute("style");
    const regex = new RegExp(`${property}\\s*:\\s*([^;]+)`, "i");
    const match = styleAttr.match(regex);
    return match ? match[1].trim() : "";
  }

  // Helper to walk up and find the first ancestor with a non-transparent background
  function findBgAncestor(el) {
    let current = el;
    while (current && current.nodeType === 1) {
      const bgColor = getInlineStyle(current, "background-color");
      const bgImage =
        getInlineStyle(current, "background-image") ||
        getInlineStyle(current, "background");
      if (
        (bgColor && bgColor !== "transparent" && bgColor !== "rgba(0,0,0,0)") ||
        (bgImage && bgImage !== "none")
      ) {
        return current;
      }
      current = current.parentElement;
    }
    return null;
  }

  // Helper to walk up and find the first ancestor with a non-inherited text color
  function findTextAncestor(el) {
    let current = el;
    while (current && current.nodeType === 1) {
      const color = getInlineStyle(current, "color");
      if (color && color !== "inherit") {
        return current;
      }
      current = current.parentElement;
    }
    return null;
  }

  // Find ancestors
  const bgAncestor = findBgAncestor(element);
  const textAncestor = element;

  // Set the issue's xpath and sourceHtml to the background color element
  if (bgAncestor) {
    issue.xpath = Html.findXpathFromElement(bgAncestor);
    issue.sourceHtml = Html.toString(bgAncestor); // <-- Set sourceHtml to the correct scope
  }

  // Store the text color element's xpath in metadata
  if (textAncestor && bgAncestor) {
    // Compute relative xpath from bgAncestor to textAncestor
    function getRelativeXpath(from, to) {
      let path = [];
      let current = to;
      while (current && current !== from) {
        let tagName = current.tagName.toLowerCase();
        let siblings = Array.from(current.parentNode.children).filter(
          (sibling) => sibling.tagName.toLowerCase() === tagName
        );
        let index = siblings.indexOf(current) + 1;
        path.unshift(`${tagName}[${index}]`);
        current = current.parentNode;
      }
      return path.length ? path.join("/") : "";
    }
    // Parse metadata if it's a string
    if (typeof issue.metadata === "string") {
      try {
        issue.metadata = JSON.parse(issue.metadata);
      } catch (e) {
        issue.metadata = {};
      }
    }
    issue.metadata = issue.metadata || {};
    issue.metadata.textColorXpath = getRelativeXpath(bgAncestor, textAncestor);
    issue.metadata.focusXpath = Html.findXpathFromElement(element);
    issue.metadata = JSON.stringify(issue.metadata);
  }
  // Return false to indicate this issue should not be ignored
  return false;
};

const checkImgAltBackground = (issue, element) => {
  if (!(element instanceof HTMLElement)) return false;

  // Read inline style safely
  const styleAttr = element.getAttribute("style") || "";
  if (!styleAttr) return false;

  // Normalize: lowercase, collapse spaces, strip trailing semicolons, set regex
  const style = styleAttr.toLowerCase().replace(/\s+/g, " ").trim();
  const gradientRegex =
    /background(?:-image)?\s*:\s*[^;]*(linear|radial|conic|repeating-(?:linear|radial))-gradient\s*\(/;

  // Return true if any gradient type is found
  return gradientRegex.test(style);
};

const runCustomChecks = (issue, element, parsedDocument = null) => {
  if (issue.scanRuleId === "aria_hidden_nontabbable") {
    return checkAriaHiddenNontabbable(issue, element, parsedDocument);
  } else if (issue.scanRuleId === "aria_role_valid") {
    return checkAriaRoleValid(issue, element);
  } else if (issue.scanRuleId === "element_tabbable_visible") {
    return checkElementTabbableVisible(issue, element);
  } else if (issue.scanRuleId === "img_alt_background") {
    return checkImgAltBackground(issue, element);
  } else if (issue.scanRuleId === "style_color_misuse") {
    return checkStyleColorMisuse(issue, element);
  } else if (issue.scanRuleId === "table_headers_related") {
    return checkTableHeadersRelated(issue, element);
  } else if (issue.scanRuleId === "table_layout_linearized") {
    return checkTableLayoutLinearized(issue, element);
  } else if (issue.scanRuleId === "text_block_heading") {
    return checkTextBlockHeading(issue, element);
  } else if (issue.scanRuleId === "text_contrast_sufficient") {
    return checkTextContrastSufficient(issue, element, parsedDocument);
  }
  return false;
};

/********************************************************************************************
 * TODO: Find a more consistent way to map modules that works with less bespoke data.
 * In Canvas, the modules and moduleItems have names and links, but do not have the
 * contentItemId, which is necessary to match the issue to the content. The only current
 * data that matches are the moduleItem's page_url are the contentItem's lmsContentId,
 * which are both the same internal link URL.
 *
 * Canvas Content Item Data:
 *   contentType: "page"
 *   id: 61
 *   lmsContentId: "4-dot-1-2-name-role-value-input-fields"
 *   status: true
 *   title: "4.1.2 Name, Role, Value - Input Fields"
 *   updated: "2025-01-13T13:46:05+00:00"
 *   url: "https://canvas.dev.cdl.ucf.edu/courses/383/pages/4-dot-1-2-name-role-value-input-fields"
 *
 * Canvas Section Item Data:
 *   html_url: "https://canvas.dev.cdl.ucf.edu/courses/383/modules/items/3896"
 *   id: 3896
 *   indent: 0
 *   module_id: 562
 *   page_url: "4-dot-1-2-name-role-value-input-fields"
 *   position: 1
 *   published: true
 *   quiz_lti: false
 *   title: "4.1.2 Name, Role, Value - Input Fields"
 *   type: "Page"
 *   url: "https://canvas.dev.cdl.ucf.edu/api/v1/courses/383/pages/4-dot-1-2-name-role-value-input-fields"
 *
 *******************************************************************************************/

const getSectionsFromContentItem = (contentSections, contentItem) => {
  if (!contentSections || contentSections.length === 0) {
    return [];
  }

  let itemSections = [];
  contentSections.forEach((section) => {
    let tempSectionId = section.id;
    section.items.forEach((item) => {
      if (item.page_url && item.page_url === contentItem.lmsContentId) {
        itemSections.push(tempSectionId.toString());
      }
    });
  });
  return itemSections;
};

const getSectionsFromFile = (contentSections, fileData) => {
  if (!contentSections || contentSections.length === 0) {
    return [];
  }

  let fileSections = [];
  contentSections.forEach((section) => {
    let tempSectionId = section.id;
    section.items.forEach((item) => {
      if (
        item.type === "File" &&
        item.content_id &&
        item.content_id.toString() === fileData.lmsFileId.toString()
      ) {
        fileSections.push({
          moduleId: tempSectionId,
          itemPosition: item.position,
          contentItemTitle: section.title,
          contentItemUrl: section.url,
          contentType: "section",
          indent: item.indent,
          itemId: item.id,
        });
      }
    });
  });
  return fileSections;
};

const getReferenceFromSection = (contentSections, sectionId) => {
  if (!contentSections || contentSections.length === 0) {
    return null;
  }

  let sectionReference = null;
  contentSections.forEach((section) => {
    if (section.id.toString() === sectionId.toString()) {
      sectionReference = {
        contentItemId: section.id,
        contentItemTitle: section.title,
        contentItemUrl: section.url || "",
        contentType: "section",
      };
    }
  });
  return sectionReference;
};

export function analyzeReport(report) {
  let tempReport = {
    issues: report.issues || 0,
    potentialIssues: report.potentialIssues || 0,
    unreviewedFiles: report.unreviewedFiles || 0,
    issuesFixed: report.issuesFixed || 0,
    issuesReviewed: report.issuesReviewed || 0,
    potentialIssuesFixed: report.potentialIssuesFixed || 0,
    potentialIssuesReviewed: report.potentialIssuesReviewed || 0,
    reviewedFiles: report.reviewedFiles || 0,
    highestScanRule: report.highestScanRule || '',
    contentHandled:
      (report.issuesFixed || 0) +
      (report.issuesReviewed || 0) +
      (report.potentialIssuesFixed || 0) +
      (report.potentialIssuesReviewed || 0),
    contentSections: [...report.contentSections],
    created: report.created || 0,
    files: { ...report.files },
    id: report.id || 0,
  };

  let usedContentItems = {};
  let parsedDocuments = {};
  let activeIssues = [];
  let ignoredIssues = [];
  let scanCounts = {
    errors: 0,
    potentials: 0,
    suggestions: 0,
    files: 0,
  };
  let scanRules = {};
  let sessionIssues = {};
  let sessionFiles = {};
  let currentTime = new Date();
  let millisecondsInADay = 86400000; // 1000 * 60 * 60 * 24
  let tempContentResolved = 0;

  const parser = new DOMParser()
  const fileReferences = {}
  const mediaReferences = {}
  const fileUrlPattern = /\/files\/(\d+)/
  const mediaFileUrlPattern = /\/media_attachments_iframe\/(\d+)/

  // Parse every document only once. Not every content item will have issues, but we need to parse each one anyway
  // so we can scan them for references to course files.
  Object.values(report.contentItems).forEach((contentItem) => {
    contentItem.sections = getSectionsFromContentItem(report.contentSections, contentItem)
    if(contentItem.body) {
      let contentItemReference = {
        contentItemId: contentItem.id,
        contentItemBody: contentItem.body,
        contentItemTitle: contentItem.title,
        contentItemUrl: contentItem.url,
        contentItemLmsId: contentItem.lmsContentId,
        contentType: contentItem.contentType
      };

      let tempBody = parser.parseFromString(contentItem.body, 'text/html');

      // Get all of the links to files in the content item. Links can be to any file, INCLUDING media files.
      let links = tempBody.getElementsByTagName('a')

      for(let i = 0; i < links.length; i++) {
        let link = links[i];
        let href = link.getAttribute('href');
        if(href) {
          let fileMatch = href.match(fileUrlPattern);
          if(fileMatch && fileMatch[1]) {
            let fileId = fileMatch[1];
            if(!fileReferences[fileId]) {
              fileReferences[fileId] = [];
            }
            fileReferences[fileId].push(contentItemReference);
          }
          let mediaMatch = href.match(mediaFileUrlPattern);
          if(mediaMatch && mediaMatch[1]) {
            let mediaId = mediaMatch[1];
            if (!mediaReferences[mediaId]) {
              mediaReferences[mediaId] = [];
            }
            mediaReferences[mediaId].push(contentItemReference);
          }
        }
      }

      // Get all of the iframes with media files (audio, video) in the content item.
      // <source> elements are used in native <video> and <audio> elements. I haven't gotten them to
      // work in Canvas, but best to account for them being used here.
      let mediaLinks = tempBody.querySelectorAll("iframe, source");

      for (let i = 0; i < mediaLinks.length; i++) {
        let mediaLink = mediaLinks[i];
        let src = mediaLink.getAttribute('src');
        if (src) {
          let mediaMatch = src.match(mediaFileUrlPattern);
          if (mediaMatch && mediaMatch[1]) {
            let mediaId = mediaMatch[1];
            if (!mediaReferences[mediaId]) {
              mediaReferences[mediaId] = [];
            }
            mediaReferences[mediaId].push(contentItemReference);
          }
        }
      }
      
      parsedDocuments[contentItem.id] = tempBody;
      usedContentItems[contentItem.id] = contentItem;
    }
  });

  let contentItemXpathForm = {};

  report.issues.forEach((issue) => {
    // By default, we assume the issue is included in the final report.
    let issueIgnored = false;

    // If the issue is "unresolved" (0), we need to see if it exists in the relevant content item
    // and if it has the "phpally-ignore" or "udoit-ignore-rule-id" class. If so, we ignore it.
    if (issue.status === 0) {
      // Get the relevant content item
      let contentItemId = issue.contentItemId;

      if (parsedDocuments[contentItemId]) {
        // In the initial scan, whatever comes back is saved to both the issue.xpath and issue.sourceHtml variables.
        let element = Html.findElementWithIssue(
          parsedDocuments[contentItemId],
          issue,
        );
        if (element) {
          issue.sourceHtml = Html.toString(element);
          let elementClasses = element.getAttribute("class");
          if (elementClasses) {
            let specificError =
              "udoit-ignore-" + issue.scanRuleId.replaceAll("_", "-");
            let classesArray = elementClasses.split(" ");
            if (
              classesArray.includes("phpally-ignore") ||
              classesArray.includes(specificError)
            ) {
              // If the scanner found it, but it has an 'ignore' class, don't include it.
              issueIgnored = true;
            }
          }

          if (runCustomChecks(issue, element, parsedDocuments[contentItemId])) {
            // If there are custom checks that indicate we should ignore this issue, do so.
            issueIgnored = true;
          }
        } else {
          // If we can't find the element in the content item body, we have to ignore the issue.
          issueIgnored = true;
        }

        // Lastly, if the same ContentItem + XPath is already an issue FOR THE SAME FORM, then ignore.
        if (!contentItemXpathForm[contentItemId]) {
          contentItemXpathForm[contentItemId] = {};
        }
        if (!contentItemXpathForm[contentItemId][issue.xpath]) {
          contentItemXpathForm[contentItemId][issue.xpath] = [];
        }

        // The Review-Only form instead uses the scan rule to check for duplicates.
        let formName = formNameFromRule(issue.scanRuleId);
        if (formName === formNames.REVIEW_ONLY) {
          formName = issue.scanRuleId;
        }

        if (contentItemXpathForm[contentItemId][issue.xpath].includes(formName)) {
          issueIgnored = true;
        }
        else {
          contentItemXpathForm[contentItemId][issue.xpath].push(formName);
        }
      }
    } else {
      if (issue.fixedOn) {
        let fixedOnTime = new Date(issue.fixedOn);
        if (currentTime - fixedOnTime < millisecondsInADay) {
          sessionIssues[issue.id] =
            issue.status === 1 ? ISSUE_STATE.SAVED : ISSUE_STATE.RESOLVED;
        }
      }
    }

    if (!issueIgnored) {
      activeIssues.push(issue);

      if(issue.status === 0) {
        if(issue.type === 'error') {
          scanCounts.errors += 1
        }
        else if(issue.type === 'potential') {
          scanCounts.potentials += 1
        }
        else if(issue.type === 'suggestion') {
          scanCounts.suggestions += 1
        }

        if(!(issue.scanRuleId in scanRules)) {
          scanRules[issue.scanRuleId] = 1
        }
        else {
          scanRules[issue.scanRuleId] += 1
        }
      }
      else {
        tempContentResolved += 1
      }

      if (
        !usedContentItems[issue.contentItemId] &&
        report.contentItems[issue.contentItemId]
      ) {
        usedContentItems[issue.contentItemId] =
          report.contentItems[issue.contentItemId];
      }
    } else {
      ignoredIssues.push(issue);
    }
  });

  // We're double-dipping here.
  // Each file should have a list of sections it appears in for filtering, and that means that
  // each reference to a file should add its parent section to the list.
  // We ALSO want a list of references to include the section(s) the file appears in outside of
  // references (like when the file is linked in the modules directly).
  const lmsIdToFileMap = {};
  report.files.forEach((file) => {
    // Check file type to assign proper reference
    if (MEDIA_FILE_TYPES.includes(file.fileType)) {
      file.references = mediaReferences[parseInt(file.lmsFileId)] || []
      const sectionRefs = getSectionsFromFile(report.contentSections, file)
      file.sectionRefs = sectionRefs ? sectionRefs: []
    } 
    else {
      file.references = fileReferences[parseInt(file.lmsFileId)] || []
      const sectionRefs =  getSectionsFromFile(report.contentSections, file)
      file.sectionRefs = sectionRefs ? sectionRefs : []
    }
  })

  let tempFilesReviewed = 0;
  Object.values(report.files).forEach((file) => {
    if (file.reviewed) {
      tempFilesReviewed += 1;
    } else {
      scanCounts.files += 1;
    }

    lmsIdToFileMap[file.lmsFileId] = file;
  });

  report.files.forEach((file) => {
    if (lmsIdToFileMap[file.metadata.replacementFileId]) {
      file.replacement = lmsIdToFileMap[file.metadata.replacementFileId];
      let tempFile = file.replacement;
      while (tempFile.replacement) {
        tempFile = tempFile.replacement;
      }
      file.replacement = tempFile;
    }
    if (file.reviewed) {
      const fixedOn = new Date(file.updated);
      if (currentTime - fixedOn < millisecondsInADay) {
        sessionFiles[file.id] = file.replacement
          ? ISSUE_STATE.SAVED
          : ISSUE_STATE.RESOLVED;
      }
    }
  })
  scanCounts.resolved = tempContentResolved

  
  activeIssues = groupListIssues(activeIssues, parsedDocuments);
  
  tempReport.issues = activeIssues
  tempReport.scanCounts = scanCounts
  tempReport.scanRules = scanRules
  tempReport.files = {...report.files}
  tempReport.contentItems = usedContentItems
  tempReport.sessionIssues = sessionIssues
  tempReport.sessionFiles = sessionFiles
  tempReport.reviewedFiles = tempFilesReviewed
  tempReport.contentHandled = tempContentResolved
  tempReport.ignoredIssues = ignoredIssues

  return tempReport
}
